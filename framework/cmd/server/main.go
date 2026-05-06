package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	"github.com/brick/gin-ai-starter/framework/internal/bootstrap"
	"github.com/brick/gin-ai-starter/framework/internal/config"
	"github.com/brick/gin-ai-starter/framework/internal/repository"
	"github.com/brick/gin-ai-starter/framework/pkg/email"
	"github.com/brick/gin-ai-starter/framework/internal/handler"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
	"github.com/brick/gin-ai-starter/framework/internal/middleware"
)

// logPanicAndExit records a panic (value + stack) then exits non-zero.
//
// recover only stops the panic in this goroutine; it does not fix partial startup
// or bring the HTTP listener back. Omitting Exit can leave the process “running”
// with exit code 0 (main) or with no server (ListenAndServe goroutine)—bad for ops.
// Exiting lets systemd/K8s replace the instance. If logger is nil, slog.Default is used.
func logPanicAndExit(logger *slog.Logger, where string, recovered any) {
	if logger == nil {
		logger = slog.Default()
	}
	logger.Error("panic recovered",
		"where", where,
		"panic", recovered,
		"stack", string(debug.Stack()),
	)
	os.Exit(2)
}

func main() {
	var logger *slog.Logger
	defer func() {
		if r := recover(); r != nil {
			logPanicAndExit(logger, "main", r)
		}
	}()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", "error", err)
		os.Exit(1)
	}
	logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))

	baseCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	cpuCores := runtime.NumCPU()

	db, err := bootstrap.InitPostgres(baseCtx, logger, cfg, cpuCores)
	if err != nil {
		logger.Error("postgres init failed", "error", err)
		os.Exit(1)
	}
	redisClient, err := bootstrap.InitRedis(baseCtx, logger, cfg, cpuCores)
	if err != nil {
		logger.Error("redis init failed", "error", err)
		os.Exit(1)
	}
	kafkaPublisher := bootstrap.InitKafka(cfg)

	bundle, err := i18n.Load()
	if err != nil {
		logger.Error("i18n load failed", "error", err)
		os.Exit(1)
	}

	mail := email.NewSender(logger, cfg)

	app := &appctx.AppContext{
		BaseCtx:  baseCtx,
		Config:   cfg,
		CPUCores: cpuCores,
		Logger:   logger,
		DB:       db,
		Users:    repository.NewUserRepository(db),
		Redis:    redisClient,
		Kafka:    kafkaPublisher,
		Mail:     mail,
		I18n:     bundle,
	}
	defer app.Close()

	r := gin.New()
	if err := r.SetTrustedProxies(cfg.HTTP.TrustedProxyCIDRs); err != nil {
		logger.Error("SetTrustedProxies failed", "error", err)
		os.Exit(1)
	}
	r.Use(gin.Logger(), gin.Recovery(), middleware.LocaleMiddleware(cfg.I18n.DefaultLocale))
	handler.New(app).RegisterRoutes(r)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
	}

	logger.Info("HTTP server starting", "addr", srv.Addr)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logPanicAndExit(logger, "http.ListenAndServe", r)
			}
		}()
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("HTTP server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-baseCtx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown failed", "error", err)
		os.Exit(1)
	}
}
