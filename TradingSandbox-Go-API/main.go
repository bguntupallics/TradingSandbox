package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/shopspring/decimal"

	goauth "github.com/bhargavguntupalli/tradingsandbox-go-api/auth"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/config"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/db"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/handler"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/middleware"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/scheduler"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/ws"
)

func main() {
	// Load config
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "err", err)
		os.Exit(1)
	}

	// Use JSON logging in production for CloudWatch Logs Insights
	if cfg.AppEnv == "prod" {
		slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	}

	// Connect to database
	database, err := db.Connect(cfg)
	if err != nil {
		slog.Error("failed to connect to database", "err", err)
		os.Exit(1)
	}
	defer database.Close()
	slog.Info("connected to database")

	// Initialize repos
	roleRepo := repo.NewRoleRepo(database)
	userRepo := repo.NewUserRepo(database)
	tradeRepo := repo.NewTradeRepo(database)
	holdingRepo := repo.NewHoldingRepo(database)
	pendingOrderRepo := repo.NewPendingOrderRepo(database)
	notifRepo := repo.NewNotificationRepo(database)
	snapshotRepo := repo.NewPortfolioSnapshotRepo(database)
	watchlistRepo := repo.NewWatchlistRepo(database)
	dailyPriceRepo := repo.NewDailyPriceRepo(database)
	stockSplitRepo := repo.NewStockSplitRepo(database)
	recoveryCodeRepo := repo.NewRecoveryCodeRepo(database)
	searchHistoryRepo := repo.NewSearchHistoryRepo(database)

	// Seed data
	ctx := context.Background()

	if err := db.Migrate(ctx, database); err != nil {
		slog.Error("failed to migrate database", "err", err)
		os.Exit(1)
	}

	// Ensure stock_splits table exists
	if err := stockSplitRepo.EnsureTable(ctx); err != nil {
		slog.Error("failed to ensure stock_splits table", "err", err)
		os.Exit(1)
	}

	// Ensure search_history table exists
	if err := searchHistoryRepo.EnsureTable(ctx); err != nil {
		slog.Error("failed to ensure search_history table", "err", err)
		os.Exit(1)
	}

	// Ensure session_revocations table exists
	if err := userRepo.EnsureSessionTable(ctx); err != nil {
		slog.Error("failed to ensure session_revocations table", "err", err)
		os.Exit(1)
	}

	// Ensure recovery_codes table exists
	if err := recoveryCodeRepo.EnsureTable(ctx); err != nil {
		slog.Error("failed to ensure recovery_codes table", "err", err)
		os.Exit(1)
	}

	// Ensure portfolio_value_points table exists
	if err := snapshotRepo.EnsurePointsTable(ctx); err != nil {
		slog.Error("failed to ensure portfolio_value_points table", "err", err)
		os.Exit(1)
	}

	if err := seedData(ctx, cfg, roleRepo, userRepo); err != nil {
		slog.Error("failed to seed data", "err", err)
		os.Exit(1)
	}

	// Initialize auth primitives
	jwtMgr := goauth.NewJWTManager(cfg.JWTSecret, cfg.JWTExpirationMs)
	cookieMgr := goauth.NewCookieManager(cfg.CookieSecure, cfg.CookieDomain, cfg.JWTExpirationMs)

	// Initialize Google OAuth2
	var googleOAuth *goauth.GoogleOAuth2
	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "" {
		redirectURL := cfg.BackendURL + "/login/oauth2/code/google"
		googleOAuth, err = goauth.NewGoogleOAuth2(cfg.GoogleClientID, cfg.GoogleClientSecret, redirectURL)
		if err != nil {
			slog.Error("failed to initialize Google OAuth2", "err", err)
		} else if googleOAuth != nil {
			slog.Info("Google OAuth2 configured")
		}
	}

	// Initialize services
	attemptLimiter := service.NewAttemptLimiter()
	passwordChecker := service.NewPasswordChecker("https://api.pwnedpasswords.com")
	priceSvc := service.NewPriceService(cfg.FastAPIBaseURL, cfg.FastAPIAccessKey, dailyPriceRepo)
	notifSvc := service.NewNotificationService(notifRepo, userRepo)
	snapshotSvc := service.NewSnapshotService(snapshotRepo, userRepo, tradeRepo, priceSvc)
	userSvc := service.NewUserService(userRepo, roleRepo, recoveryCodeRepo, snapshotRepo, notifRepo, attemptLimiter, passwordChecker)
	searchHistorySvc := service.NewSearchHistoryService(searchHistoryRepo, userRepo)
	authSvc := service.NewAuthService(userRepo, roleRepo, jwtMgr, attemptLimiter)
	tradingSvc := service.NewTradingService(userRepo, tradeRepo, holdingRepo, pendingOrderRepo, notifRepo, priceSvc, snapshotSvc)
	splitSvc := service.NewSplitService(holdingRepo, tradeRepo, pendingOrderRepo, stockSplitRepo, notifRepo, dailyPriceRepo, userRepo, snapshotRepo, priceSvc)
	watchlistSvc := service.NewWatchlistService(watchlistRepo, userRepo, priceSvc)

	// Initialize handlers
	authHandler := handler.NewAuthHandler(authSvc, userSvc, cookieMgr, cfg.FrontendURL)
	accountHandler := handler.NewAccountHandler(userSvc, authSvc, cookieMgr)
	tradeHandler := handler.NewTradeHandler(tradingSvc, snapshotSvc)
	priceHandler := handler.NewPriceHandler(priceSvc)
	notifHandler := handler.NewNotificationHandler(notifSvc)
	watchlistHandler := handler.NewWatchlistHandler(watchlistSvc)
	searchHistoryHandler := handler.NewSearchHistoryHandler(searchHistorySvc)
	adminHandler := handler.NewAdminHandler()
	oauth2Handler := handler.NewOAuth2Handler(googleOAuth, authSvc, userRepo, roleRepo, notifRepo, cookieMgr, cfg.FrontendURL)

	// Initialize WebSocket hub
	priceHub := ws.NewHub(priceSvc)
	hubCtx, hubCancel := context.WithCancel(ctx)
	defer hubCancel()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("WebSocket hub panicked", "err", r)
			}
		}()
		priceHub.Run(hubCtx)
	}()

	wsHandler := handler.NewWSHandler(priceHub, jwtMgr, userRepo.SessionActive)

	// Initialize rate limiters
	rateLimiter := middleware.NewRateLimiter(cfg.RateLimitMaxRequests, cfg.RateLimitWindowMs, cfg.TrustProxy)
	userRateLimiter := middleware.NewUserRateLimiter(cfg.UserRateLimitMaxRequests, cfg.UserRateLimitWindowMs)

	// Build router
	r := chi.NewRouter()

	// Global middleware
	r.Use(middleware.Recovery)
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.Logging)
	r.Use(cors.Handler(middleware.CORSOptions(cfg.CORSAllowedOrigins)))

	// Health check (public)
	r.Get("/actuator/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"UP"}`))
	})

	// WebSocket (auth handled inline in handler)
	r.Get("/ws/prices", wsHandler.HandleConnect)

	// OAuth2 endpoints (public)
	r.Get("/oauth2/authorize/google", oauth2Handler.Authorize)
	r.Get("/login/oauth2/code/google", oauth2Handler.Callback)

	// Auth endpoints (public, rate-limited)
	r.Route("/api/auth", func(r chi.Router) {
		r.Use(rateLimiter.Handler)
		r.Post("/register", authHandler.Register)
		r.Post("/login", authHandler.Login)
		r.Post("/login/", authHandler.Login)
		r.Post("/logout", authHandler.Logout)
		r.Post("/recover", authHandler.RecoverAccount)
	})

	// Protected API routes
	r.Group(func(r chi.Router) {
		r.Use(middleware.JWTAuth(jwtMgr, userRepo.SessionActive))
		r.Use(userRateLimiter.Handler)

		// Session check. Runs on every page load, so it uses the per-user limit
		// rather than the strict per-IP one that protects login.
		r.Get("/api/auth/me", authHandler.Me)

		// Account
		r.Get("/api/account", accountHandler.GetProfile)
		r.Get("/api/account/", accountHandler.GetProfile)
		r.Get("/api/account/balance", accountHandler.GetBalance)
		r.Get("/api/account/theme", accountHandler.GetTheme)
		r.Post("/api/account/update", accountHandler.UpdateProfile)
		r.Post("/api/account/update/balance/credit", accountHandler.CreditBalance)
		r.Post("/api/account/update/balance/debit", accountHandler.DebitBalance)
		r.Post("/api/account/change-theme", accountHandler.ChangeTheme)
		r.Post("/api/account/complete-profile", accountHandler.CompleteProfile)
		r.Post("/api/account/reset", accountHandler.ResetAccount)
		r.Post("/api/account/change-password", accountHandler.ChangePassword)
		r.Get("/api/account/recovery-codes", accountHandler.CountRecoveryCodes)
		r.Post("/api/account/recovery-codes", accountHandler.RegenerateRecoveryCodes)

		// Trade
		r.Post("/api/trade/execute", tradeHandler.ExecuteTrade)
		r.Get("/api/trade/portfolio", tradeHandler.GetPortfolio)
		r.Get("/api/trade/holdings/{symbol}", tradeHandler.GetHolding)
		r.Get("/api/trade/history", tradeHandler.GetTradeHistory)
		r.Get("/api/trade/pending-orders", tradeHandler.GetPendingOrders)
		r.Delete("/api/trade/pending-orders/{id}", tradeHandler.CancelPendingOrder)
		r.Get("/api/trade/portfolio/history", tradeHandler.GetPortfolioHistory)
		r.Get("/api/trade/portfolio/close", tradeHandler.GetPortfolioClose)

		// Prices
		r.Get("/api/prices/{symbol}/latest-trade", priceHandler.LatestTrade)
		r.Get("/api/prices/{symbol}/day/{date}", priceHandler.StockDay)
		r.Get("/api/prices/market-hours/{date}", priceHandler.MarketHours)
		r.Get("/api/prices/market-status", priceHandler.MarketStatus)
		r.Get("/api/prices/{symbol}/period/{period}", priceHandler.GetByPeriod)
		r.Get("/api/prices/search/{query}", priceHandler.SearchStocks)
		r.Get("/api/prices/validate/{symbol}", priceHandler.ValidateSymbol)
		r.Get("/api/prices/company-info/{symbol}", priceHandler.GetCompanyInfo)
		r.Get("/api/prices/{symbol}/last-week", priceHandler.LastWeek)
		r.Get("/api/prices/{symbol}/last-month", priceHandler.LastMonth)
		r.Get("/api/prices/{symbol}/last-year", priceHandler.LastYear)
		r.Get("/api/prices/{symbol}/{date}", priceHandler.GetOne)

		// Notifications
		r.Get("/api/notifications", notifHandler.GetNotifications)
		r.Get("/api/notifications/unread-count", notifHandler.GetUnreadCount)
		r.Post("/api/notifications/{id}/read", notifHandler.MarkAsRead)
		r.Post("/api/notifications/mark-all-read", notifHandler.MarkAllAsRead)

		// Watchlist
		r.Get("/api/watchlist", watchlistHandler.GetWatchlist)
		r.Post("/api/watchlist/{symbol}", watchlistHandler.Add)
		r.Delete("/api/watchlist/{symbol}", watchlistHandler.Remove)
		r.Get("/api/watchlist/{symbol}/status", watchlistHandler.IsWatching)

		// Search History
		r.Get("/api/search-history", searchHistoryHandler.GetHistory)
		r.Post("/api/search-history/{symbol}", searchHistoryHandler.RecordSearch)
		r.Delete("/api/search-history/{symbol}", searchHistoryHandler.RemoveSearch)
		r.Delete("/api/search-history", searchHistoryHandler.ClearHistory)

		// Admin
		r.Route("/api/admin", func(r chi.Router) {
			r.Use(middleware.RequireRole("ROLE_ADMIN"))
			r.Get("/stats", adminHandler.GetStats)
		})
	})

	// Start schedulers
	sched := scheduler.New(tradingSvc, snapshotSvc, priceSvc, splitSvc)
	schedCtx, schedCancel := context.WithCancel(ctx)
	defer schedCancel()
	sched.Start(schedCtx, snapshotSvc, splitSvc)

	// Prewarm popular company info in background
	go service.PrewarmCompanyInfo(ctx, priceSvc, holdingRepo, watchlistRepo)

	// Start server
	addr := fmt.Sprintf(":%d", cfg.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh

		slog.Info("shutting down...")
		hubCancel()
		sched.Stop()

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	slog.Info("server starting", "addr", addr, "env", cfg.AppEnv)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("server failed", "err", err)
		os.Exit(1)
	}
}

func seedData(ctx context.Context, cfg *config.Config, roleRepo *repo.RoleRepo, userRepo *repo.UserRepo) error {
	// Seed roles
	if err := roleRepo.SeedAll(ctx); err != nil {
		return fmt.Errorf("seeding roles: %w", err)
	}
	slog.Info("roles seeded")

	// Seed admin user
	existing, err := userRepo.FindByUsername(ctx, cfg.AdminUsername)
	if err != nil {
		return fmt.Errorf("checking admin user: %w", err)
	}
	if existing != nil {
		slog.Info("admin user already exists", "username", cfg.AdminUsername)
		return nil
	}

	adminRole, err := roleRepo.FindByName(ctx, model.RoleAdmin)
	if err != nil || adminRole == nil {
		return fmt.Errorf("ROLE_ADMIN not found")
	}

	hashed, err := goauth.HashPassword(cfg.AdminPassword)
	if err != nil {
		return fmt.Errorf("hashing admin password: %w", err)
	}

	admin := &model.User{
		Username:        cfg.AdminUsername,
		Password:        &hashed,
		Email:           cfg.AdminEmail,
		FirstName:       cfg.AdminFirstName,
		LastName:        cfg.AdminLastName,
		EmailVerified:   true,
		ThemePreference: "SYSTEM",
		CashBalance:     decimal.NewFromFloat(100000.00),
		RoleID:          adminRole.ID,
		AuthProvider:    "LOCAL",
		ProfileComplete: true,
	}

	if err := userRepo.Create(ctx, admin); err != nil {
		return fmt.Errorf("creating admin user: %w", err)
	}
	slog.Info("admin user created", "username", cfg.AdminUsername)
	return nil
}
