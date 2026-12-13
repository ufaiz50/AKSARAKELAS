package main

import (
	"context"
	"errors"
	"golang-rest-api-template/pkg/api"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/middleware"
	"golang-rest-api-template/pkg/storage"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/gin-gonic/gin"
)

// @title           E-Raport API
// @version         1.0
// @description     This is a sample server celler server.
// @termsOfService  http://swagger.io/terms/

// @contact.name   API Support
// @contact.url    http://www.swagger.io/support
// @contact.email  support@swagger.io

// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html

// @host      localhost:8001
// @BasePath  /api/v1

// @securityDefinitions.apikey JwtAuth
// @in header
// @name Authorization

// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name X-API-Key

// @externalDocs.description  OpenAPI
// @externalDocs.url          https://swagger.io/resources/open-api/
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func runServer(ctx context.Context, srv *http.Server, db database.Database, logger *zap.Logger) error {
	prunerCtx, cancelPruner := context.WithCancel(ctx)
	defer cancelPruner()

	var wg sync.WaitGroup
	api.StartRefreshTokenPruner(prunerCtx, db, logger, &wg)
	if db != nil {
		bgWorker := api.NewBackgroundJobWorker(db, middleware.NewOptionalRedisClient(), logger)
		bgWorker.Start(prunerCtx, &wg)
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		cancelPruner()
		wg.Wait()
		return err
	case <-ctx.Done():
		cancelPruner()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		shutdownErr := srv.Shutdown(shutdownCtx)
		serveErr := <-errCh
		wg.Wait()
		if shutdownErr != nil {
			return shutdownErr
		}
		return serveErr
	}
}

func main() {
	db := database.NewDatabase()
	dbWrapper := &database.GormDatabase{DB: db}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger, _ := zap.NewProduction()
	defer logger.Sync()

	if strings.EqualFold(strings.TrimSpace(os.Getenv("ENV")), "production") {
		gin.SetMode(gin.ReleaseMode)
	}
	auth.MustEnsureJwtKey()
	if gin.Mode() == gin.ReleaseMode || strings.EqualFold(strings.TrimSpace(os.Getenv("ENV")), "production") {
		storage.MustNewFromEnv(ctx)
	} else if _, err := storage.ValidateFromEnv(ctx); err != nil {
		log.Printf("Warning: storage readiness check failed (%s): %v", storage.ActiveDriverName(), err)
	}

	r := api.NewRouter(logger, dbWrapper, &ctx)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8001"
	}
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":" + port
	}
	srv := newHTTPServer(addr, r)
	if err := runServer(ctx, srv, dbWrapper, logger); err != nil {
		stop()
		log.Fatal(err)
	}
}
