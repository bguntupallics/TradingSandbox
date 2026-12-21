#!/bin/bash

# TradingSandbox Builder (brazil-build style)
# Unified build, run, and test system for all services

set -e  # Exit on error

# Load configuration
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CONFIG_FILE="$SCRIPT_DIR/bb.config"

if [ -f "$CONFIG_FILE" ]; then
    source "$CONFIG_FILE"
else
    echo "Warning: bb.config not found, using defaults"
    # Default values
    API_PORT=8080
    FRONTEND_PORT=5173
    DATA_PORT=8000
    API_DIR="TradingSandbox-Go-API"
    FRONTEND_DIR="TradingSandbox-FrontEnd"
    DATA_DIR="DataAcquisition"
    VITE_HOST="localhost"
    UVICORN_RELOAD="--reload"
    PYTHON_VENV_DIR="venv"
    USE_COLORS=1
fi

# Colors for output
if [ "$USE_COLORS" = "1" ]; then
    RED='\033[0;31m'
    GREEN='\033[0;32m'
    YELLOW='\033[1;33m'
    BLUE='\033[0;34m'
    NC='\033[0m' # No Color
else
    RED=''
    GREEN=''
    YELLOW=''
    BLUE=''
    NC=''
fi

# Helper functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

# Load environment variables from API .env file
load_env() {
    if [ -f "$ENV_FILE" ]; then
        log_info "Loading environment from $ENV_FILE"
        set -a  # automatically export all variables
        source "$ENV_FILE"
        set +a
    else
        log_warn ".env file not found at $ENV_FILE"
        log_warn "Run './builder setup' to create environment files"
    fi
}

# Load environment variables from DataAcquisition .env file
load_data_env() {
    local data_env="$DATA_DIR/.env"
    if [ -f "$data_env" ]; then
        log_info "Loading environment from $data_env"
        set -a
        source "$data_env"
        set +a
    else
        log_warn "DataAcquisition .env not found at $data_env"
        log_warn "Run './builder setup' to create environment files"
    fi
}

# Build commands
build_api() {
    log_info "Building API (Go)..."
    cd "$SCRIPT_DIR/$API_DIR"
    if [ -n "$GO_BUILD_FLAGS" ]; then
        go build $GO_BUILD_FLAGS -o bin/api .
    else
        go build -o bin/api .
    fi
    cd "$SCRIPT_DIR"
    log_success "API build complete (bin/api)"
}

build_frontend() {
    log_info "Building Frontend (npm)..."
    cd "$SCRIPT_DIR/$FRONTEND_DIR"
    npm install ${NPM_INSTALL_OPTS}
    cd "$SCRIPT_DIR"
    log_success "Frontend build complete"
}

build_data() {
    log_info "Setting up DataAcquisition (Python)..."
    cd "$SCRIPT_DIR/$DATA_DIR"

    # Check if venv is properly set up
    if [ ! -f "$PYTHON_VENV_DIR/bin/activate" ]; then
        log_info "Creating virtual environment..."
        # Remove incomplete venv if it exists
        [ -d "$PYTHON_VENV_DIR" ] && rm -rf "$PYTHON_VENV_DIR"

        # Try uv first, then fall back to python3 -m venv
        if command -v uv &>/dev/null; then
            uv venv --python 3.12 "$PYTHON_VENV_DIR"
        elif ! python3 -m venv "$PYTHON_VENV_DIR"; then
            log_error "Failed to create virtual environment."
            log_error "Install uv (recommended): curl -LsSf https://astral.sh/uv/install.sh | sh"
            cd "$SCRIPT_DIR"
            return 1
        fi
    fi

    # Use uv pip if available (works even without pip in the venv)
    if command -v uv &>/dev/null; then
        uv pip install --python "$PYTHON_VENV_DIR/bin/python" -q -r requirements.txt
    else
        source "$PYTHON_VENV_DIR/bin/activate"
        pip install -q -r requirements.txt
        deactivate
    fi
    cd "$SCRIPT_DIR"
    log_success "DataAcquisition setup complete"
}

build_all() {
    log_info "Building all services..."
    build_api
    build_frontend
    build_data
    log_success "All services built successfully!"
}

# Health check helper
wait_for_health() {
    local url=$1
    local service_name=$2
    local max_attempts=${3:-30}
    local attempt=1

    log_info "Waiting for $service_name to be ready..."
    while [ $attempt -le $max_attempts ]; do
        if curl -s "$url" >/dev/null 2>&1; then
            log_success "$service_name is ready"
            return 0
        fi
        sleep 1
        attempt=$((attempt + 1))
    done

    log_error "$service_name failed to become ready after $max_attempts seconds"
    return 1
}

# Run commands
run_api() {
    log_info "Running API on port $API_PORT..."
    load_env
    cd "$SCRIPT_DIR/$API_DIR"
    go run .
}

run_frontend() {
    log_info "Running Frontend on port $FRONTEND_PORT..."
    cd "$SCRIPT_DIR/$FRONTEND_DIR"
    npm run dev -- --host "$VITE_HOST" --port "$FRONTEND_PORT"
}

run_data() {
    log_info "Running DataAcquisition on port $DATA_PORT..."
    load_data_env
    cd "$SCRIPT_DIR/$DATA_DIR"
    source "$PYTHON_VENV_DIR/bin/activate"
    uvicorn src.api:app $UVICORN_RELOAD --host 0.0.0.0 --port "$DATA_PORT"
}

run_all() {
    log_info "Starting all services..."
    load_env
    load_data_env

    # Check prerequisites
    if [ ! -f "$SCRIPT_DIR/$DATA_DIR/$PYTHON_VENV_DIR/bin/activate" ]; then
        log_error "DataAcquisition venv not found. Run './builder build' first."
        exit 1
    fi

    if [ ! -f "$SCRIPT_DIR/$DATA_DIR/.env" ]; then
        log_error "DataAcquisition .env not found. Run './builder setup' first."
        exit 1
    fi

    if [ ! -f "$ENV_FILE" ]; then
        log_error "API .env not found at $ENV_FILE. Run './builder setup' first."
        exit 1
    fi

    # Ensure PostgreSQL is running
    if ! lsof -ti:${DB_PORT:-5432} >/dev/null 2>&1; then
        log_info "PostgreSQL not detected on port ${DB_PORT:-5432}, starting via Docker..."
        if ! db_start; then
            log_error "Failed to start PostgreSQL. Start Docker Desktop and try again, or start Postgres manually."
            exit 1
        fi
    else
        log_info "PostgreSQL already running on port ${DB_PORT:-5432}"
    fi

    # Track PIDs for cleanup
    PIDS=()

    # Cleanup function
    cleanup() {
        log_info "Stopping all services..."
        for pid in "${PIDS[@]}"; do
            kill -TERM "$pid" 2>/dev/null || true
            pkill -TERM -P "$pid" 2>/dev/null || true
        done
        sleep 1
        for pid in "${PIDS[@]}"; do
            kill -9 "$pid" 2>/dev/null || true
            pkill -9 -P "$pid" 2>/dev/null || true
        done
        log_success "All services stopped"
        exit 0
    }

    cleanup_on_failure() {
        log_error "Service failed to start. Stopping all services..."
        for pid in "${PIDS[@]}"; do
            kill "$pid" 2>/dev/null || true
        done
        exit 1
    }

    # Start Data service in background
    log_info "Starting DataAcquisition..."
    cd "$SCRIPT_DIR/$DATA_DIR"
    source "$PYTHON_VENV_DIR/bin/activate"
    uvicorn src.api:app $UVICORN_RELOAD --host 0.0.0.0 --port "$DATA_PORT" &
    DATA_PID=$!
    PIDS+=($DATA_PID)
    deactivate
    cd "$SCRIPT_DIR"

    sleep 1
    if ! kill -0 "$DATA_PID" 2>/dev/null; then
        log_error "DataAcquisition failed to start"
        cleanup_on_failure
    fi
    log_info "DataAcquisition process started (PID: $DATA_PID)"

    if ! wait_for_health "http://localhost:$DATA_PORT/health" "DataAcquisition" 30; then
        cleanup_on_failure
    fi

    # Start API in background
    log_info "Starting API..."
    cd "$SCRIPT_DIR/$API_DIR"
    go run . &
    API_PID=$!
    PIDS+=($API_PID)
    cd "$SCRIPT_DIR"

    sleep 1
    if ! kill -0 "$API_PID" 2>/dev/null; then
        log_error "API failed to start"
        cleanup_on_failure
    fi
    log_info "API process started (PID: $API_PID)"

    if ! wait_for_health "http://localhost:$API_PORT/actuator/health" "API" 15; then
        cleanup_on_failure
    fi

    # Start Frontend
    log_info "Starting Frontend..."
    cd "$SCRIPT_DIR/$FRONTEND_DIR"
    npm run dev -- --host "$VITE_HOST" --port "$FRONTEND_PORT" &
    FRONTEND_PID=$!
    PIDS+=($FRONTEND_PID)
    cd "$SCRIPT_DIR"

    sleep 2
    if ! kill -0 "$FRONTEND_PID" 2>/dev/null; then
        log_error "Frontend failed to start"
        cleanup_on_failure
    fi
    log_success "Frontend started (PID: $FRONTEND_PID)"

    echo ""
    log_success "All services started successfully!"
    echo ""
    echo -e "  ${GREEN}Frontend:${NC}        http://localhost:$FRONTEND_PORT"
    echo -e "  ${GREEN}API:${NC}             http://localhost:$API_PORT"
    echo -e "  ${GREEN}DataAcquisition:${NC} http://localhost:$DATA_PORT"
    echo -e "  ${GREEN}FastAPI Docs:${NC}    http://localhost:$DATA_PORT/docs"
    echo ""
    log_warn "Press Ctrl+C to stop all services"

    trap cleanup INT TERM
    wait
}

# Database commands
db_start() {
    log_info "Starting PostgreSQL via Docker..."

    # Check if Docker daemon is accessible
    if ! docker info >/dev/null 2>&1; then
        log_error "Cannot connect to Docker daemon."
        log_error "Please start Docker Desktop first, then try again."
        return 1
    fi

    if docker ps --format '{{.Names}}' | grep -q "^tradingsandbox-postgres$"; then
        log_info "PostgreSQL container already running"
        return 0
    fi

    if docker ps -a --format '{{.Names}}' | grep -q "^tradingsandbox-postgres$"; then
        log_info "Starting existing container..."
        docker start tradingsandbox-postgres
    else
        log_info "Creating new PostgreSQL container..."
        docker run -d \
            --name tradingsandbox-postgres \
            -e POSTGRES_DB=${DB_NAME:-tradingsandbox} \
            -e POSTGRES_PASSWORD=${POSTGRES_PASSWORD:-postgres} \
            -p ${DB_PORT:-5432}:5432 \
            -v tradingsandbox-pgdata:/var/lib/postgresql/data \
            postgres:15-alpine
    fi

    # Wait for PostgreSQL to be ready
    log_info "Waiting for PostgreSQL to accept connections..."
    local attempt=0
    while [ $attempt -lt 30 ]; do
        if docker exec tradingsandbox-postgres pg_isready -U postgres >/dev/null 2>&1; then
            log_success "PostgreSQL is ready on port ${DB_PORT:-5432}"
            return 0
        fi
        sleep 1
        attempt=$((attempt + 1))
    done

    log_error "PostgreSQL failed to become ready"
    return 1
}

db_stop() {
    log_info "Stopping PostgreSQL container..."
    docker stop tradingsandbox-postgres 2>/dev/null || true
    log_success "PostgreSQL stopped"
}

db_reset() {
    log_warn "This will delete ALL data in the database!"
    read -p "Are you sure? (y/N) " confirm
    if [ "$confirm" = "y" ] || [ "$confirm" = "Y" ]; then
        docker stop tradingsandbox-postgres 2>/dev/null || true
        docker rm tradingsandbox-postgres 2>/dev/null || true
        docker volume rm tradingsandbox-pgdata 2>/dev/null || true
        log_success "Database reset. Run './builder db-start' to recreate."
    else
        log_info "Cancelled"
    fi
}

# Setup command — creates env files and checks prerequisites
setup() {
    log_info "Setting up TradingSandbox development environment..."
    echo ""

    # Check prerequisites
    local missing=0

    echo -e "${BLUE}Checking prerequisites...${NC}"

    if command -v go &>/dev/null; then
        log_success "Go: $(go version)"
    else
        log_error "Go not found (need Go 1.23+)"
        missing=1
    fi

    if command -v node &>/dev/null; then
        log_success "Node.js: $(node --version)"
    else
        log_error "Node.js not found (need 18+)"
        missing=1
    fi

    if command -v python3 &>/dev/null; then
        log_success "Python: $(python3 --version)"
    else
        log_error "Python3 not found"
        missing=1
    fi

    if command -v docker &>/dev/null; then
        log_success "Docker: $(docker --version | cut -d' ' -f3)"
    else
        log_warn "Docker not found — you'll need to run PostgreSQL another way"
    fi

    echo ""

    # Check/create API .env
    if [ -f "$ENV_FILE" ]; then
        log_info "API .env already exists at $ENV_FILE"
    else
        local example_env="$SCRIPT_DIR/$API_DIR/.env.example"
        if [ -f "$example_env" ]; then
            log_info "Creating API .env from template..."
            cp "$example_env" "$ENV_FILE"
            log_success "Created $ENV_FILE — edit it with your settings"
        else
            log_warn "No .env.example found at $example_env"
            log_warn "Create $ENV_FILE manually with your environment variables"
        fi
    fi

    # Check/create DataAcquisition .env
    local data_env="$SCRIPT_DIR/$DATA_DIR/.env"
    if [ -f "$data_env" ]; then
        log_info "DataAcquisition .env already exists"

        # Check if Alpaca keys are set
        if grep -q "YOUR_ALPACA_KEY_HERE" "$data_env" 2>/dev/null; then
            log_warn "Alpaca API keys not set in $data_env"
            log_warn "Get your keys from: https://app.alpaca.markets/paper/dashboard/overview"
            log_warn "Then edit: $data_env"
        fi
    else
        log_warn "DataAcquisition .env not found at $data_env"
        log_warn "Create it with ALPACA_API_KEY, ALPACA_API_SECRET, and ACCESS_KEY_HASH"
    fi

    # Check/create Frontend .env
    local frontend_env="$SCRIPT_DIR/$FRONTEND_DIR/.env"
    if [ -f "$frontend_env" ]; then
        log_info "Frontend .env already exists"
    else
        log_info "Creating Frontend .env..."
        echo "VITE_API_BASE=http://localhost:$API_PORT" > "$frontend_env"
        log_success "Created $frontend_env"
    fi

    echo ""

    if [ $missing -eq 0 ]; then
        log_success "Prerequisites look good!"
        echo ""
        echo -e "${BLUE}Next steps:${NC}"
        echo "  1. Add your Alpaca API keys to $data_env"
        echo "     Get keys: https://app.alpaca.markets/paper/dashboard/overview"
        echo ""
        echo "  2. Start PostgreSQL:"
        echo "     ./builder db-start"
        echo ""
        echo "  3. Build all services:"
        echo "     ./builder build"
        echo ""
        echo "  4. Run everything:"
        echo "     ./builder run-all"
        echo ""
        echo "  5. Open http://localhost:$FRONTEND_PORT"
    else
        log_error "Some prerequisites are missing — install them first"
    fi
}

# Test commands
test_api() {
    log_info "Running API tests..."
    load_env
    cd "$SCRIPT_DIR/$API_DIR"
    go test ./...
    cd "$SCRIPT_DIR"
    log_success "API tests complete"
}

test_frontend() {
    log_info "Running Frontend tests..."
    cd "$SCRIPT_DIR/$FRONTEND_DIR"
    npx vitest run
    log_info "Running Frontend linter..."
    npm run lint
    cd "$SCRIPT_DIR"
    log_success "Frontend tests and lint complete"
}

test_data() {
    log_info "Running DataAcquisition tests..."
    cd "$SCRIPT_DIR/$DATA_DIR"
    if [ ! -f "$PYTHON_VENV_DIR/bin/activate" ]; then
        log_warn "Python virtual environment not properly set up."
        log_warn "Run './builder build-data' first"
        log_warn "Skipping DataAcquisition tests."
        cd "$SCRIPT_DIR"
        return 0
    fi
    source "$PYTHON_VENV_DIR/bin/activate"
    pytest
    deactivate
    cd "$SCRIPT_DIR"
    log_success "DataAcquisition tests complete"
}

test_integration() {
    log_info "Running Go API integration tests..."
    load_env
    load_data_env

    local STARTED_DB=false
    local STARTED_DATA=false
    local STARTED_API=false
    local INT_PIDS=()

    _int_cleanup() {
        log_info "Stopping services started for integration tests..."
        for pid in "${INT_PIDS[@]}"; do
            kill "$pid" 2>/dev/null || true
            wait "$pid" 2>/dev/null || true
        done
    }

    # 1. Postgres
    if ! lsof -ti:${DB_PORT:-5432} >/dev/null 2>&1; then
        log_info "Starting PostgreSQL..."
        db_start
        STARTED_DB=true
    else
        log_info "PostgreSQL already running"
    fi

    # 2. FastAPI
    if ! curl -sf http://localhost:${DATA_PORT:-8000}/health >/dev/null 2>&1; then
        log_info "Starting DataAcquisition..."
        cd "$SCRIPT_DIR/$DATA_DIR"
        source "$PYTHON_VENV_DIR/bin/activate"
        uvicorn src.api:app --host 0.0.0.0 --port "$DATA_PORT" &
        INT_PIDS+=($!)
        STARTED_DATA=true
        deactivate
        cd "$SCRIPT_DIR"

        if ! wait_for_health "http://localhost:$DATA_PORT/health" "DataAcquisition" 30; then
            _int_cleanup
            exit 1
        fi
    else
        log_info "DataAcquisition already running"
    fi

    # 3. Go API
    if ! curl -sf http://localhost:${API_PORT:-8080}/actuator/health >/dev/null 2>&1; then
        log_info "Starting Go API..."
        cd "$SCRIPT_DIR/$API_DIR"
        go run . &
        INT_PIDS+=($!)
        STARTED_API=true
        cd "$SCRIPT_DIR"

        if ! wait_for_health "http://localhost:$API_PORT/actuator/health" "API" 15; then
            _int_cleanup
            exit 1
        fi
    else
        log_info "Go API already running"
    fi

    log_info "All services ready — running tests..."

    local TEST_PASSED=true
    cd "$SCRIPT_DIR/$API_DIR"
    if ! go test -tags integration -v -count=1 .; then
        TEST_PASSED=false
    fi
    cd "$SCRIPT_DIR"

    _int_cleanup

    if [ "$TEST_PASSED" = "false" ]; then
        log_error "Integration tests failed!"
        exit 1
    fi
    log_success "Integration tests passed!"
}

test_all() {
    log_info "Running all tests..."
    test_api
    test_frontend
    test_data
    log_success "All tests passed!"
}

# Clean commands
clean_api() {
    log_info "Cleaning API..."
    cd "$SCRIPT_DIR/$API_DIR"
    rm -rf bin/
    cd "$SCRIPT_DIR"
    log_success "API cleaned"
}

clean_frontend() {
    log_info "Cleaning Frontend..."
    cd "$SCRIPT_DIR/$FRONTEND_DIR"
    rm -rf dist node_modules
    cd "$SCRIPT_DIR"
    log_success "Frontend cleaned"
}

clean_data() {
    log_info "Cleaning DataAcquisition..."
    cd "$SCRIPT_DIR/$DATA_DIR"
    rm -rf "$PYTHON_VENV_DIR" __pycache__ .pytest_cache
    find . -type d -name "__pycache__" -exec rm -rf {} + 2>/dev/null || true
    cd "$SCRIPT_DIR"
    log_success "DataAcquisition cleaned"
}

clean_all() {
    log_info "Cleaning all services..."
    clean_api
    clean_frontend
    clean_data
    log_success "All services cleaned!"
}

# Help command
show_help() {
    cat << EOF
TradingSandbox Builder

Usage: ./builder <command>

SETUP:
  setup              Check prerequisites and create env files
  db-start           Start PostgreSQL via Docker
  db-stop            Stop PostgreSQL container
  db-reset           Delete all database data (destructive!)

BUILD COMMANDS:
  build              Build all services (no tests)
  build-api          Build Go API binary
  build-frontend     Build Frontend only (npm install)
  build-data         Setup DataAcquisition venv + deps

RUN COMMANDS:
  run-api            Run API service (go run)
  run-frontend       Run Frontend dev server
  run-data           Run DataAcquisition service
  run-all            Run all services concurrently

TEST COMMANDS:
  test               Run all tests
  test-api           Run API tests (go test)
  test-frontend      Run Frontend tests and lint
  test-data          Run DataAcquisition tests
  test-integration   Run Go API integration tests (auto-starts services)

CLEAN COMMANDS:
  clean              Clean all build artifacts
  clean-api          Clean API binary
  clean-frontend     Clean Frontend only
  clean-data         Clean DataAcquisition only

OTHER COMMANDS:
  help               Show this help message
  config             Show current configuration
  status             Show running services
  stop               Stop all running services

QUICK START:
  ./builder setup        # Check prereqs, create .env files
  # Edit DataAcquisition/.env with your Alpaca keys
  ./builder db-start     # Start PostgreSQL
  ./builder build        # Build everything
  ./builder run-all      # Run all services
  # Open http://localhost:5173

EOF
}

# Main command dispatcher
case "$1" in
    # Setup commands
    setup)
        setup
        ;;
    db-start|db)
        db_start
        ;;
    db-stop)
        db_stop
        ;;
    db-reset)
        db_reset
        ;;

    # Build commands
    build)
        build_all
        ;;
    build-api)
        build_api
        ;;
    build-frontend)
        build_frontend
        ;;
    build-data)
        build_data
        ;;

    # Run commands
    run-api)
        run_api
        ;;
    run-frontend)
        run_frontend
        ;;
    run-data)
        run_data
        ;;
    run-all)
        run_all
        ;;

    # Test commands
    test)
        test_all
        ;;
    test-api)
        test_api
        ;;
    test-frontend)
        test_frontend
        ;;
    test-data)
        test_data
        ;;
    test-integration)
        test_integration
        ;;

    # Clean commands
    clean)
        clean_all
        ;;
    clean-api)
        clean_api
        ;;
    clean-frontend)
        clean_frontend
        ;;
    clean-data)
        clean_data
        ;;

    # Utility commands
    config)
        echo -e "${BLUE}Current Configuration:${NC}"
        echo "API Port: $API_PORT"
        echo "Frontend Port: $FRONTEND_PORT"
        echo "Data Port: $DATA_PORT"
        echo "Database: $DB_HOST:$DB_PORT/$DB_NAME"
        echo "API Env File: $ENV_FILE"
        echo "Data Env File: $DATA_DIR/.env"
        echo "Frontend Env File: $FRONTEND_DIR/.env"
        echo ""
        echo "Edit bb.config to change these settings"
        ;;

    status)
        log_info "Checking TradingSandbox service status..."

        echo ""
        echo -e "${BLUE}PostgreSQL:${NC}"
        if docker ps --format '{{.Names}}' 2>/dev/null | grep -q "^tradingsandbox-postgres$"; then
            echo "  Running (Docker container: tradingsandbox-postgres)"
        elif lsof -ti:${DB_PORT:-5432} >/dev/null 2>&1; then
            echo "  Running on port ${DB_PORT:-5432} (native/other)"
        else
            echo "  Not running"
        fi

        echo -e "\n${BLUE}API (Go):${NC}"
        if lsof -ti:${API_PORT:-8080} >/dev/null 2>&1; then
            echo "  Running on port ${API_PORT:-8080}"
        else
            echo "  Not running"
        fi

        echo -e "\n${BLUE}Frontend (Vite):${NC}"
        if lsof -ti:${FRONTEND_PORT:-5173} >/dev/null 2>&1; then
            echo "  Running on port ${FRONTEND_PORT:-5173}"
        else
            echo "  Not running"
        fi

        echo -e "\n${BLUE}DataAcquisition (uvicorn):${NC}"
        if lsof -ti:${DATA_PORT:-8000} >/dev/null 2>&1; then
            echo "  Running on port ${DATA_PORT:-8000}"
        else
            echo "  Not running"
        fi

        echo ""
        echo -e "${BLUE}Environment files:${NC}"
        [ -f "$ENV_FILE" ] && echo "  $ENV_FILE" || echo "  $ENV_FILE (MISSING)"
        [ -f "$DATA_DIR/.env" ] && echo "  $DATA_DIR/.env" || echo "  $DATA_DIR/.env (MISSING)"
        [ -f "$FRONTEND_DIR/.env" ] && echo "  $FRONTEND_DIR/.env" || echo "  $FRONTEND_DIR/.env (MISSING)"
        ;;

    stop)
        log_warn "Stopping TradingSandbox services..."

        # Function to kill by port with retry
        kill_port() {
            local port=$1
            local service_name=$2
            local max_attempts=3
            local attempt=1

            while [ $attempt -le $max_attempts ]; do
                if lsof -ti:$port >/dev/null 2>&1; then
                    if [ $attempt -eq 1 ]; then
                        lsof -ti:$port 2>/dev/null | xargs -r kill 2>/dev/null || true
                        sleep 0.5
                    else
                        lsof -ti:$port 2>/dev/null | xargs -r kill -9 2>/dev/null || true
                        sleep 0.5
                    fi

                    if ! lsof -ti:$port >/dev/null 2>&1; then
                        return 0
                    fi
                    attempt=$((attempt + 1))
                else
                    return 0
                fi
            done

            if lsof -ti:$port >/dev/null 2>&1; then
                log_error "$service_name still running on port $port after $max_attempts attempts"
                return 1
            fi
            return 0
        }

        log_info "Stopping API (Go)..."
        pkill -9 -f "tradingsandbox-go-api" 2>/dev/null || true
        pkill -9 -f "go run.*TradingSandbox-Go-API" 2>/dev/null || true
        kill_port ${API_PORT:-8080} "API"

        log_info "Stopping Frontend (Vite)..."
        pkill -9 -f "vite" 2>/dev/null || true
        pkill -9 -f "node.*TradingSandbox-FrontEnd" 2>/dev/null || true
        kill_port ${FRONTEND_PORT:-5173} "Frontend"

        log_info "Stopping DataAcquisition (uvicorn)..."
        pkill -9 -f "uvicorn" 2>/dev/null || true
        pkill -9 -f "python.*DataAcquisition" 2>/dev/null || true
        kill_port ${DATA_PORT:-8000} "DataAcquisition"

        ALL_STOPPED=true
        for port in ${API_PORT:-8080} ${FRONTEND_PORT:-5173} ${DATA_PORT:-8000}; do
            if lsof -ti:$port >/dev/null 2>&1; then
                log_error "Port $port still in use"
                ALL_STOPPED=false
            fi
        done

        if [ "$ALL_STOPPED" = "true" ]; then
            log_success "All services stopped and ports freed"
        else
            log_error "Some services may still be running. Run './builder status' to check"
            exit 1
        fi
        ;;

    # Help
    help|--help|-h|"")
        show_help
        ;;

    *)
        log_error "Unknown command: $1"
        echo ""
        show_help
        exit 1
        ;;
esac
