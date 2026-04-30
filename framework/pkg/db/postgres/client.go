package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func Open(
	ctx context.Context,
	logger *slog.Logger,
	host string,
	port int,
	user string,
	password string,
	dbName string,
	sslMode string,
	cpuCores int,
	maxOpenConns int,
	maxIdleConns int,
	connMaxLifetimeSec int,
	connMaxIdleTimeSec int,
) (*sqlx.DB, error) {
	dsn := buildDSN(host, port, user, password, dbName, sslMode)
	db, err := sqlx.ConnectContext(ctx, "pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	if maxIdleConns > maxOpenConns {
		maxIdleConns = maxOpenConns
	}
	if maxOpenConns > 0 {
		db.SetMaxOpenConns(maxOpenConns)
	}
	db.SetMaxIdleConns(maxIdleConns)
	if connMaxLifetimeSec > 0 {
		db.SetConnMaxLifetime(time.Duration(connMaxLifetimeSec) * time.Second)
	}
	if connMaxIdleTimeSec > 0 {
		db.SetConnMaxIdleTime(time.Duration(connMaxIdleTimeSec) * time.Second)
	}

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	if logger != nil {
		logger.Info("PostgreSQL connected",
			"host", host,
			"port", port,
			"database", dbName,
			"cpu_cores", cpuCores,
			"max_open_conns", maxOpenConns,
			"max_idle_conns", maxIdleConns,
			"conn_max_lifetime_sec", connMaxLifetimeSec,
			"conn_max_idle_time_sec", connMaxIdleTimeSec,
		)
	}
	return db, nil
}

func buildDSN(host string, port int, user string, password string, dbName string, sslMode string) string {
	q := url.Values{}
	q.Set("sslmode", sslMode)

	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     host + ":" + strconv.Itoa(port),
		Path:     "/" + dbName,
		RawQuery: q.Encode(),
	}
	return u.String()
}
