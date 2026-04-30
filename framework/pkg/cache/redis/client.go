package redis

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Open creates a Redis client, verifies connectivity with Ping, and logs pool settings when logger is non-nil.
func Open(
	ctx context.Context,
	logger *slog.Logger,
	addr string,
	password string,
	db int,
	cpuCores int,
	poolSize int,
	minIdleConns int,
	connMaxIdleTimeSec int,
	connMaxLifetimeSec int,
) (*goredis.Client, error) {
	client := New(addr, password, db, poolSize, minIdleConns, connMaxIdleTimeSec, connMaxLifetimeSec)
	if err := HealthCheck(ctx, client); err != nil {
		_ = client.Close()
		return nil, err
	}
	if logger != nil {
		logger.Info("Redis connected",
			"addr", addr,
			"db", db,
			"cpu_cores", cpuCores,
			"pool_size", poolSize,
			"min_idle_conns", minIdleConns,
			"conn_max_idle_time_sec", connMaxIdleTimeSec,
			"conn_max_lifetime_sec", connMaxLifetimeSec,
		)
	}
	return client, nil
}

func New(
	addr string,
	password string,
	db int,
	poolSize int,
	minIdleConns int,
	connMaxIdleTimeSec int,
	connMaxLifetimeSec int,
) *goredis.Client {
	if minIdleConns > poolSize {
		minIdleConns = poolSize
	}
	opts := &goredis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		PoolSize:     poolSize,
		MinIdleConns: minIdleConns,
	}
	if connMaxIdleTimeSec > 0 {
		opts.ConnMaxIdleTime = time.Duration(connMaxIdleTimeSec) * time.Second
	}
	if connMaxLifetimeSec > 0 {
		opts.ConnMaxLifetime = time.Duration(connMaxLifetimeSec) * time.Second
	}
	return goredis.NewClient(opts)
}

func HealthCheck(ctx context.Context, client *goredis.Client) error {
	if err := client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping redis: %w", err)
	}
	return nil
}
