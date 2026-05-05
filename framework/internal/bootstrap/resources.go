package bootstrap

import (
	"context"
	"log/slog"

	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"

	"github.com/brick/gin-ai-starter/framework/internal/config"
	"github.com/brick/gin-ai-starter/framework/internal/mq"
	redisclient "github.com/brick/gin-ai-starter/framework/pkg/cache/redis"
	"github.com/brick/gin-ai-starter/framework/pkg/common"
	"github.com/brick/gin-ai-starter/framework/pkg/db/postgres"
	kafkapub "github.com/brick/gin-ai-starter/framework/pkg/mq/kafka"
)

func InitPostgres(ctx context.Context, logger *slog.Logger, cfg config.Config, cpuCores int) (*sqlx.DB, error) {
	maxOpenConns := common.ScaledByCPU(cpuCores, cfg.PG.MaxOpenConnsPerCore, cfg.PG.MinTotalMaxOpenConns)
	maxIdleConns := common.ScaledByCPU(cpuCores, cfg.PG.MaxIdleConnsPerCore, cfg.PG.MinTotalMaxIdleConns)
	if maxIdleConns > maxOpenConns {
		maxIdleConns = maxOpenConns
	}

	return postgres.Open(
		ctx,
		logger,
		cfg.PG.Host,
		cfg.PG.Port,
		cfg.PG.User,
		cfg.PG.Password,
		cfg.PG.DBName,
		cfg.PG.SSLMode,
		cpuCores,
		maxOpenConns,
		maxIdleConns,
		cfg.PG.ConnMaxLifetimeSec,
		cfg.PG.ConnMaxIdleTimeSec,
	)
}

func InitRedis(ctx context.Context, logger *slog.Logger, cfg config.Config, cpuCores int) (*redis.Client, error) {
	poolSize := common.ScaledByCPU(cpuCores, cfg.Redis.PoolSizePerCore, cfg.Redis.MinTotalPoolSize)
	minIdle := common.ScaledByCPU(cpuCores, cfg.Redis.MinIdleConnsPerCore, cfg.Redis.MinTotalMinIdleConns)
	if minIdle > poolSize {
		minIdle = poolSize
	}

	return redisclient.Open(
		ctx,
		logger,
		cfg.Redis.Addr,
		cfg.Redis.Password,
		cfg.Redis.DB,
		cpuCores,
		poolSize,
		minIdle,
		cfg.Redis.ConnMaxIdleTimeSec,
		cfg.Redis.ConnMaxLifetimeSec,
	)
}

func InitKafka(cfg config.Config) mq.Publisher {
	return kafkapub.NewPublisher(cfg.Kafka.Brokers)
}
