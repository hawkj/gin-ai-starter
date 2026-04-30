package bootstrap

import (
	"context"
	"log/slog"

	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"

	"github.com/brick/gin-ai-starter/framework/internal/config"
	"github.com/brick/gin-ai-starter/framework/internal/mq"
	redisclient "github.com/brick/gin-ai-starter/framework/pkg/cache/redis"
	"github.com/brick/gin-ai-starter/framework/pkg/db/postgres"
	kafkapub "github.com/brick/gin-ai-starter/framework/pkg/mq/kafka"
)

func InitPostgres(ctx context.Context, logger *slog.Logger, cfg config.Config, cpuCores int) (*sqlx.DB, error) {
	maxOpenConns, maxIdleConns := PostgresPoolSize(cfg, cpuCores)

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

func PostgresPoolSize(cfg config.Config, cpuCores int) (maxOpenConns int, maxIdleConns int) {
	maxOpenConns = scaledByCPU(cpuCores, cfg.PG.MaxOpenConnsPerCore, cfg.PG.MinTotalMaxOpenConns)
	maxIdleConns = scaledByCPU(cpuCores, cfg.PG.MaxIdleConnsPerCore, cfg.PG.MinTotalMaxIdleConns)
	if maxIdleConns > maxOpenConns {
		maxIdleConns = maxOpenConns
	}
	return
}

func scaledByCPU(cpuCores int, perCore int, minTotal int) int {
	if cpuCores < 1 {
		cpuCores = 1
	}
	if perCore < 0 {
		perCore = 0
	}
	total := cpuCores * perCore
	if total < minTotal {
		total = minTotal
	}
	return total
}

func RedisPoolSize(cfg config.Config, cpuCores int) (poolSize int, minIdleConns int) {
	poolSize = scaledByCPU(cpuCores, cfg.Redis.PoolSizePerCore, cfg.Redis.MinTotalPoolSize)
	minIdleConns = scaledByCPU(cpuCores, cfg.Redis.MinIdleConnsPerCore, cfg.Redis.MinTotalMinIdleConns)
	if minIdleConns > poolSize {
		minIdleConns = poolSize
	}
	return
}

func InitRedis(ctx context.Context, logger *slog.Logger, cfg config.Config, cpuCores int) (*redis.Client, error) {
	poolSize, minIdle := RedisPoolSize(cfg, cpuCores)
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
