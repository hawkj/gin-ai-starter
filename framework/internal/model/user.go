package model

import (
	"database/sql"
	"time"
)

// User maps the public.users table (migrations 0001 + 0002). Keep in sync with SQL when schema changes.
type User struct {
	ID            int64          `db:"id"`
	UUID          string         `db:"uuid"`
	Email         string         `db:"email"`
	PasswordHash  string         `db:"password_hash"`
	Status        int            `db:"status"` // 1 = active, 2 = banned (see design doc)
	CreatedAt     time.Time      `db:"created_at"`
	UpdatedAt     time.Time      `db:"updated_at"`
	LastLoginAt   sql.NullTime   `db:"last_login_at"`
	TokenVersion  int64          `db:"token_version"`
}

const (
	UserStatusActive  = 1
	UserStatusBanned  = 2
)
