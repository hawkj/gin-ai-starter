package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppName string
	Port    string
	HTTP    HTTPConfig
	PG      PGConfig
	Redis   RedisConfig
	Kafka   KafkaConfig
}

func Load() Config {
	return Config{
		AppName: getEnv("APP_NAME", "gin-ai-starter"),
		Port: getEnv("APP_PORT", "8080"),
		HTTP: HTTPConfig{
			ReadHeaderTimeout: getEnvAsDuration("HTTP_READ_HEADER_TIMEOUT", 10*time.Second),
			ReadTimeout:       getEnvAsDuration("HTTP_READ_TIMEOUT", 60*time.Second),
			WriteTimeout:      getEnvAsDuration("HTTP_WRITE_TIMEOUT", 60*time.Second),
			IdleTimeout:       getEnvAsDuration("HTTP_IDLE_TIMEOUT", 120*time.Second),
		},
		PG: PGConfig{
			Host:                  getEnv("PG_HOST", "127.0.0.1"),
			Port:                  getEnvAsInt("PG_PORT", 5432),
			User:                  getEnv("PG_USER", "gin"),
			Password:              getEnv("PG_PASSWORD", "gin"),
			DBName:                getEnv("PG_DB", "gin_dev"),
			SSLMode:               getEnv("PG_SSL_MODE", "disable"),
			MaxOpenConnsPerCore:   getEnvAsInt("PG_MAX_OPEN_CONNS_PER_CORE", 8),
			MaxIdleConnsPerCore:   getEnvAsInt("PG_MAX_IDLE_CONNS_PER_CORE", 4),
			ConnMaxLifetimeSec:    getEnvAsInt("PG_CONN_MAX_LIFETIME_SEC", 1800),
			ConnMaxIdleTimeSec:    getEnvAsInt("PG_CONN_MAX_IDLE_TIME_SEC", 300),
			MinTotalMaxOpenConns:  getEnvAsInt("PG_MIN_TOTAL_MAX_OPEN_CONNS", 8),
			MinTotalMaxIdleConns:  getEnvAsInt("PG_MIN_TOTAL_MAX_IDLE_CONNS", 4),
		},
		Redis: RedisConfig{
			Addr:                  getEnv("REDIS_ADDR", "127.0.0.1:6379"),
			Password:              getEnv("REDIS_PASSWORD", "redis"),
			DB:                    getEnvAsInt("REDIS_DB", 0),
			PoolSizePerCore:       getEnvAsInt("REDIS_POOL_SIZE_PER_CORE", 16),
			MinIdleConnsPerCore:   getEnvAsInt("REDIS_MIN_IDLE_CONNS_PER_CORE", 8),
			MinTotalPoolSize:      getEnvAsInt("REDIS_MIN_TOTAL_POOL_SIZE", 16),
			MinTotalMinIdleConns:  getEnvAsInt("REDIS_MIN_TOTAL_MIN_IDLE_CONNS", 8),
			ConnMaxIdleTimeSec:    getEnvAsInt("REDIS_CONN_MAX_IDLE_TIME_SEC", 300),
			ConnMaxLifetimeSec:    getEnvAsInt("REDIS_CONN_MAX_LIFETIME_SEC", 0),
		},
		Kafka: KafkaConfig{
			Brokers: getEnvCSV("KAFKA_BROKERS", "127.0.0.1:9092"),
		},
	}
}

type HTTPConfig struct {
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
}

type PGConfig struct {
	Host                 string
	Port                 int
	User                 string
	Password             string
	DBName               string
	SSLMode              string
	MaxOpenConnsPerCore  int
	MaxIdleConnsPerCore  int
	ConnMaxLifetimeSec   int
	ConnMaxIdleTimeSec   int
	MinTotalMaxOpenConns int
	MinTotalMaxIdleConns int
}

type RedisConfig struct {
	Addr                  string
	Password              string
	DB                    int
	PoolSizePerCore       int
	MinIdleConnsPerCore   int
	MinTotalPoolSize      int
	MinTotalMinIdleConns  int
	ConnMaxIdleTimeSec    int
	ConnMaxLifetimeSec    int
}

type KafkaConfig struct {
	Brokers []string
}

func getEnv(key string, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvAsDuration(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func getEnvAsInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getEnvCSV(key string, fallback string) []string {
	v := getEnv(key, fallback)
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{fallback}
	}
	return out
}
