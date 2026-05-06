package repository

import (
	"context"

	"github.com/jmoiron/sqlx"

	"github.com/brick/gin-ai-starter/framework/internal/model"
)

// UserRepository persists users (public.users) using sqlx.
type UserRepository struct {
	db *sqlx.DB
}

func NewUserRepository(db *sqlx.DB) *UserRepository {
	return &UserRepository{db: db}
}

// UserLogin is the row shape needed for password login (subset of model.User).
type UserLogin struct {
	UUID         string `db:"uuid"`
	PasswordHash string `db:"password_hash"`
	TokenVersion int64  `db:"token_version"`
	Status       int    `db:"status"`
}

// UserSession is the row shape for refresh / logout flows.
type UserSession struct {
	UUID         string `db:"uuid"`
	TokenVersion int64  `db:"token_version"`
	Status       int    `db:"status"`
	Email        string `db:"email"`
}

// UserAccessState is what Bearer JWT validation needs from DB.
type UserAccessState struct {
	TokenVersion int64 `db:"token_version"`
	Status       int   `db:"status"`
}

func (r *UserRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := r.db.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)`, email)
	return exists, err
}

// InsertActiveUser inserts a verified user. Call within a transaction from registration verify.
func (r *UserRepository) InsertActiveUser(ctx context.Context, ext sqlx.ExtContext, userUUID, email, passwordHash string) error {
	_, err := ext.ExecContext(ctx,
		`INSERT INTO users (uuid, email, password_hash, status, token_version) VALUES ($1::uuid, $2, $3, $4, 1)`,
		userUUID, email, passwordHash, model.UserStatusActive,
	)
	return err
}

func (r *UserRepository) GetLoginByEmail(ctx context.Context, email string) (*UserLogin, error) {
	var row UserLogin
	err := r.db.GetContext(ctx, &row,
		`SELECT uuid::text AS uuid, password_hash, token_version, status FROM users WHERE email = $1`,
		email,
	)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// BumpTokenVersion increments token_version and returns the new value.
func (r *UserRepository) BumpTokenVersion(ctx context.Context, userUUID string) (int64, error) {
	var tv int64
	err := r.db.GetContext(ctx, &tv,
		`UPDATE users SET token_version = token_version + 1 WHERE uuid = $1::uuid RETURNING token_version`,
		userUUID,
	)
	return tv, err
}

func (r *UserRepository) GetSessionByUUID(ctx context.Context, userUUID string) (*UserSession, error) {
	var row UserSession
	err := r.db.GetContext(ctx, &row,
		`SELECT uuid::text AS uuid, token_version, status, email FROM users WHERE uuid = $1::uuid`,
		userUUID,
	)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// BumpTokenVersionExec increments token_version without returning the new value.
func (r *UserRepository) BumpTokenVersionExec(ctx context.Context, userUUID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE users SET token_version = token_version + 1 WHERE uuid = $1::uuid`, userUUID)
	return err
}

func (r *UserRepository) GetAccessStateByUUID(ctx context.Context, userUUID string) (*UserAccessState, error) {
	var row UserAccessState
	err := r.db.GetContext(ctx, &row,
		`SELECT token_version, status FROM users WHERE uuid = $1::uuid`,
		userUUID,
	)
	if err != nil {
		return nil, err
	}
	return &row, nil
}
