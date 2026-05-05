package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	"github.com/brick/gin-ai-starter/framework/internal/bootstrap"
	"github.com/brick/gin-ai-starter/framework/internal/config"
	"github.com/brick/gin-ai-starter/framework/internal/email"
	"github.com/brick/gin-ai-starter/framework/internal/handler"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
	"github.com/brick/gin-ai-starter/framework/internal/middleware"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", "error", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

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
		Redis:    redisClient,
		Kafka:    kafkaPublisher,
		Mail:     mail,
		I18n:     bundle,
	}
	defer app.Close()

	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), middleware.LocaleMiddleware(cfg.I18n.DefaultLocale), middleware.UIDMiddleware())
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
