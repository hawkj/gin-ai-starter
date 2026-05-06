package appctx

import (
	"context"
	"log/slog"

	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"

	"github.com/brick/gin-ai-starter/framework/internal/config"
	"github.com/brick/gin-ai-starter/framework/pkg/email"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
	"github.com/brick/gin-ai-starter/framework/internal/repository"
	"github.com/brick/gin-ai-starter/framework/pkg/mq"
)

type AppContext struct {
	BaseCtx  context.Context
	Config   config.Config
	CPUCores int
	Logger   *slog.Logger
	DB       *sqlx.DB
	Users    *repository.UserRepository
	Redis    *redis.Client
	Kafka    mq.Publisher
	Mail     email.Sender
	I18n     *i18n.Bundle
}

func (a *AppContext) Close() {
	if a.Kafka != nil {
		_ = a.Kafka.Close()
	}
	if a.Redis != nil {
		_ = a.Redis.Close()
	}
	if a.DB != nil {
		_ = a.DB.Close()
	}
}
