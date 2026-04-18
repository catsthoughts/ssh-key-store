package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yourorg/ssh-key-store/internal/config"
	"github.com/yourorg/ssh-key-store/internal/handler"
	"github.com/yourorg/ssh-key-store/internal/middleware"
	"github.com/yourorg/ssh-key-store/internal/repository"
	"github.com/yourorg/ssh-key-store/internal/service"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// maxRequestBodyFallback is used if security.max_request_body_bytes is unset
// or non-positive. 1 MiB is well above any reasonable JSON payload we accept.
const maxRequestBodyFallback int64 = 1 << 20

func main() {
	// Load configuration
	cfg := config.MustLoad(os.Getenv("ENV"), os.Getenv("CONFIG_PATH"))

	// Initialize logger
	var logger *zap.Logger
	var err error
	if cfg.Logging.Level == "debug" {
		logger, err = zap.NewDevelopment()
	} else {
		logger, err = zap.NewProduction()
	}
	if err != nil {
		panic("failed to initialize logger: " + err.Error())
	}
	defer logger.Sync() //nolint:errcheck

	// Initialize database
	db, err := initDB(cfg.Database, logger)
	if err != nil {
		logger.Fatal("Failed to connect to database", zap.Error(err))
	}

	// Note: Schema is initialized via SQL migrations in docker-compose init scripts.
	// GORM AutoMigrate is disabled to avoid conflicts.

	// Initialize repositories
	keyRepo := repository.NewKeyRepository(db, logger)
	contourRepo := repository.NewContourRepository(db)

	// Initialize services
	keyService := service.NewKeyService(keyRepo, contourRepo, logger)
	contourService := service.NewContourService(contourRepo)

	// Propagate debug-errors flag to the handler package. In production this
	// MUST be false — otherwise 5xx responses include raw DB/schema errors.
	handler.SetDebugErrors(cfg.Security.DebugErrors)

	// Initialize handlers
	keyHandler := handler.NewKeyHandler(keyService, logger).WithContourService(contourService)
	contourHandler := handler.NewContourHandler(contourService, logger)
	exportHandler := handler.NewExportHandler(keyService, logger)

	// Initialize auth middleware
	authMiddleware := middleware.NewAuthMiddleware(&cfg.Keycloak)

	// Setup Gin
	if cfg.Logging.Level == "debug" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(gin.Logger())

	// Global body-size guard: protect every handler from memory exhaustion.
	bodyLimit := cfg.Security.MaxRequestBodyBytes
	if bodyLimit <= 0 {
		bodyLimit = maxRequestBodyFallback
	}
	router.Use(middleware.MaxBodyBytes(bodyLimit))

	// Security headers on every response (nosniff, frame-deny, CSP, HSTS-if-tls).
	router.Use(middleware.SecurityHeaders())

	// CORS: explicit allow-list, no wildcards. If no origins are configured,
	// cross-origin browser requests will simply fail — which is the safe default.
	if len(cfg.Security.CORSAllowedOrigins) > 0 {
		router.Use(middleware.CORS(middleware.DefaultCORSConfig(cfg.Security.CORSAllowedOrigins)))
	}

	// Per-IP rate limiter. 0 disables the limiter for local dev only.
	router.Use(middleware.NewIPRateLimiter(cfg.Security.RateLimitRPS, cfg.Security.RateLimitBurst))

	// Health endpoints
	router.GET("/health/live", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	router.GET("/health/ready", func(c *gin.Context) {
		// Check DB connection
		sqlDB, err := db.DB()
		if err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		if err := sqlDB.Ping(); err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.Status(http.StatusOK)
	})

	// API v1 routes
	v1 := router.Group("/api/v1")

	// Public: list of active contours (for dropdowns in UI)
	v1.GET("/contours", contourHandler.ListActiveContoursHandler)

	// Public: lookup keys by username, grouped by contour.
	// Returns full public_key for copy-paste. Only public keys are stored.
	v1.GET("/users/:username/keys", keyHandler.GetKeysByUsernameHandler)

	// Public export endpoint (optional auth)
	export := v1.Group("/contours/:contourId/keys")
	export.Use(authMiddleware.Optional())
	export.GET("", exportHandler.GetContourKeysExportHandler)

	// User endpoints (require auth)
	user := v1.Group("/my")
	user.Use(authMiddleware.Handler())
	{
		user.GET("/keys", keyHandler.GetMyKeysHandler)
	}

	// Authenticated key operations
	keys := v1.Group("/contours/:contourId/keys")
	keys.Use(authMiddleware.Handler())
	{
		keys.POST("", keyHandler.AddKeyHandler)
		keys.DELETE("/:keyId", keyHandler.DeleteKeyHandler)
	}

	// Admin endpoints
	admin := v1.Group("/admin")
	admin.Use(authMiddleware.Handler(), middleware.AdminRequired())
	{
		adminContours := admin.Group("/contours")
		{
			adminContours.GET("", contourHandler.ListContoursHandler)
			adminContours.POST("", contourHandler.CreateContourHandler)
			adminContours.GET("/:id", contourHandler.GetContourHandler)
			adminContours.PUT("/:id", contourHandler.UpdateContourHandler)
			adminContours.DELETE("/:id", contourHandler.DeleteContourHandler)
		}
	}

	// Start server
	serverAddr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:         serverAddr,
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout(),
		WriteTimeout: cfg.Server.WriteTimeout(),
	}

	// Run server in goroutine
	go func() {
		logger.Info("Server listening", zap.String("address", serverAddr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("Server failed", zap.Error(err))
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	logger.Info("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout())
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Fatal("Server forced to shutdown", zap.Error(err))
	}

	logger.Info("Server exited")
}

// initDB initializes GORM DB connection with proper connection pooling.
// The DSN is built via cfg.DSN() which URL-escapes credentials so that
// special characters in the password cannot inject extra libpq parameters.
func initDB(cfg config.DatabaseConfig, logger *zap.Logger) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DSN()), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get sql.DB: %w", err)
	}

	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Duration(cfg.ConnMaxLifetime) * time.Second)

	logger.Info("Database connected",
		zap.String("host", cfg.Host),
		zap.Int("port", cfg.Port),
		zap.String("dbname", cfg.Name),
	)
	return db, nil
}
