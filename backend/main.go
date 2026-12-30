package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"pizzas-ecos/internal/config"
	"pizzas-ecos/internal/controller"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/middleware"
	"pizzas-ecos/internal/repository"
	"pizzas-ecos/internal/router"
	"pizzas-ecos/internal/security"
	"pizzas-ecos/internal/service"
)

const (
	maxBodyBytes          = 1 << 20 // 1 MB
	globalRateLimit       = 100
	globalRateWindow      = time.Second
	globalBlockDuration   = 1 * time.Minute
	loginRateLimit        = 10
	loginRateWindow       = time.Minute
	loginBlockDuration    = 5 * time.Minute
	maxRateLimiterEntries = 10000
	tokenTTL              = 8 * time.Hour
	shutdownTimeout       = 15 * time.Second
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := config.InitDB(rootCtx, cfg)
	if err != nil {
		log.Fatalf("database initialization error: %v", err)
	}
	defer func() { _ = db.Close() }()

	cryptoSvc, err := security.NewCryptoService(cfg.EncryptionKey, cfg.HMACKey)
	if err != nil {
		log.Fatalf("crypto initialization error: %v", err)
	}

	jwtManager, err := security.NewJWTManager(cfg.JWTSecret, "pizzas-ecos", tokenTTL)
	if err != nil {
		log.Fatalf("jwt initialization error: %v", err)
	}

	// Repositories & transaction manager
	txManager := repository.NewSQLTxManager(db, cfg.QueryTimeout)
	saleRepo := repository.NewPostgresSaleRepository(db, cryptoSvc, cfg.QueryTimeout)
	productRepo := repository.NewPostgresProductRepository(db, cfg.QueryTimeout)
	vendorRepo := repository.NewPostgresVendorRepository(db, cryptoSvc, cfg.QueryTimeout)
	customerRepo := repository.NewPostgresCustomerRepository(db, cryptoSvc, cfg.QueryTimeout)
	userRepo := repository.NewPostgresUserRepository(db, cryptoSvc, cfg.QueryTimeout)
	adminRepo := repository.NewPostgresAdminRepository(db, cfg.QueryTimeout)
	configRepo := repository.NewPostgresConfigRepository(db, cfg.QueryTimeout)
	donationRepo := repository.NewPostgresDonationRepository(db, cryptoSvc, cfg.QueryTimeout)
	auditRepo := repository.NewPostgresAuditRepository(db, cfg.QueryTimeout)
	idempotencyRepo := repository.NewPostgresIdempotencyRepository(db, cfg.QueryTimeout)

	// Services (shared 20s TTL catalog cache invalidated immediately on admin mutations)
	catalogCache := service.NewCatalogCache(20 * time.Second)
	saleSvc := service.NewSaleService(txManager, saleRepo, productRepo, vendorRepo, customerRepo, donationRepo)
	productSvc := service.NewCachedProductService(txManager, productRepo, catalogCache)
	vendorSvc := service.NewCachedVendorService(vendorRepo, catalogCache)
	userSvc := service.NewUserService(userRepo)
	authSvc := service.NewAuthService(userRepo, jwtManager)
	dataSvc := service.NewCachedDataService(txManager, vendorRepo, customerRepo, productRepo, adminRepo, configRepo, catalogCache)
	donationSvc := service.NewDonationService(donationRepo)
	auditSvc := service.NewAuditService(auditRepo)
	auditRec := controller.NewAuditRecorder(auditSvc, cfg.TrustedProxies)

	// Rate limiters
	globalLimiter := middleware.NewRateLimiter(globalRateLimit, globalRateWindow, globalBlockDuration, maxRateLimiterEntries)
	defer globalLimiter.Close()

	loginLimiter := middleware.NewRateLimiter(loginRateLimit, loginRateWindow, loginBlockDuration, maxRateLimiterEntries)
	defer loginLimiter.Close()

	// Router & Controllers
	handler := router.New(router.Dependencies{
		SaleCtrl:          controller.NewSaleController(saleSvc).WithAudit(auditRec).WithConfigGuard(dataSvc, userRepo),
		ProductCtrl:       controller.NewProductController(productSvc).WithAudit(auditRec),
		VendorCtrl:        controller.NewVendorController(vendorSvc).WithAudit(auditRec),
		UserCtrl:          controller.NewUserController(userSvc).WithAudit(auditRec),
		AuthCtrl:          controller.NewAuthController(authSvc).WithAudit(auditRec).WithActiveChecker(userRepo),
		DataCtrl:          controller.NewDataController(dataSvc).WithAudit(auditRec).WithDBPinger(db),
		DonationCtrl:      controller.NewDonationController(donationSvc).WithAudit(auditRec).WithConfigGuard(dataSvc, userRepo),
		AuditCtrl:         controller.NewAuditController(auditSvc),
		JWTManager:        jwtManager,
		ActiveUserChecker: userRepo,
		IdempotencyStore:  idempotencyRepo,
		GlobalLimiter:     globalLimiter,
		LoginLimiter:      loginLimiter,
		AllowedOrigins:    cfg.CORSAllowedOrigins,
		TrustedProxies:    cfg.TrustedProxies,
		MaxBodyBytes:      maxBodyBytes,
	})

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("Server started", map[string]interface{}{
			"port": cfg.Port,
			"env":  cfg.Env,
		})
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("Critical server error", "SERVER_ERROR", map[string]interface{}{"error": err.Error()})
		}
	case <-rootCtx.Done():
		logger.Info("Shutdown signal received", nil)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("Graceful shutdown failed", "SHUTDOWN_ERROR", map[string]interface{}{"error": err.Error()})
		}
	}
}
