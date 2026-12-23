# Development Environment Setup

## Prerequisites Installation

### 1. Install Go (1.26+)

```bash
# macOS (Homebrew)
brew install go

# Ubuntu/Debian/WSL2
sudo snap install go --classic
# Or download from https://go.dev/dl/

# Verify installation
go version
```

### 2. Install Node.js (for Frontend)

```bash
# Using nvm (recommended)
curl -o- https://raw.githubusercontent.com/nvm-sh/nvm/v0.39.0/install.sh | bash
source ~/.zshrc
nvm install 24
nvm use 24

# Or using apt
sudo apt-get install -y nodejs npm
```

### 3. Install Python 3 (for DataAcquisition)

```bash
sudo apt-get install -y python3 python3-pip python3-venv
```

### 4. Install Docker (for PostgreSQL)

```bash
# macOS
brew install --cask docker

# Ubuntu/Debian
sudo apt-get install -y docker.io docker-compose
```

### 5. Install Make (Optional)

```bash
sudo apt-get install -y build-essential
```

## First-Time Project Setup

After installing the prerequisites:

```bash
# 1. Setup environment variables
./builder setup

# 2. Add your Alpaca API keys to DataAcquisition/.env

# 3. Build all services
./builder build

# 4. Run tests
./builder test

# 5. Start all services
./builder run-all
```

## Troubleshooting

### Permission denied on ./builder
```bash
chmod +x ./builder
```

### Go module issues
```bash
cd TradingSandbox-Go-API && go mod tidy
```

### Database connection refused
Make sure PostgreSQL is running:
```bash
./builder db-start
```
