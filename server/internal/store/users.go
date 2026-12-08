package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"teenpatti/internal/room"
)

type User struct {
	ID            string      `json:"id"`
	Email         string      `json:"email"`
	Name          string      `json:"name"`
	Avatar        room.Avatar `json:"avatar"`
	GooglePicture string      `json:"googlePicture,omitempty"`
	HasPassword   bool        `json:"hasPassword"`
	CreatedAt     time.Time   `json:"createdAt"`
	passwordHash  string
}

func (u User) PasswordHash() string { return u.passwordHash }

func (u User) RoomUser() room.User { return room.User{ID: u.ID, Name: u.Name, Avatar: u.Avatar} }

var ErrEmailTaken = errors.New("an account with this email already exists — sign in instead")

const userCols = `id, email, name, avatar::text, google_picture, COALESCE(password_hash, ''), created_at`

func scanUser(row *sql.Row) (User, error) {
	var u User

	var avatar string

	err := row.Scan(&u.ID, &u.Email, &u.Name, &avatar, &u.GooglePicture, &u.passwordHash, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return u, room.ErrNotFound
	}

	if err != nil {
		return u, err
	}

	u.HasPassword = u.passwordHash != ""
	_ = json.Unmarshal([]byte(avatar), &u.Avatar)

	return u, nil
}

func (p *Postgres) UserByID(ctx context.Context, id string) (User, error) {
	return scanUser(p.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

func (p *Postgres) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(p.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE email = $1`, email))
}

func avatarJSON(a room.Avatar) string {
	b, _ := json.Marshal(a)
	return string(b)
}

func (p *Postgres) CreateUser(ctx context.Context, id, email, name, passwordHash string, a room.Avatar) (User, error) {
	u, err := scanUser(p.db.QueryRowContext(ctx, `INSERT INTO users (id, email, name, password_hash, avatar)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5::jsonb) ON CONFLICT (email) DO NOTHING RETURNING `+userCols,
		id, email, name, passwordHash, avatarJSON(a)))
	if errors.Is(err, room.ErrNotFound) {
		return u, ErrEmailTaken
	}

	return u, err
}

// UpsertGoogle signs in by Google ID, links an existing email account, or creates a new user.
func (p *Postgres) UpsertGoogle(ctx context.Context, newID, sub, email, name, picture string, a room.Avatar) (User, error) {
	return scanUser(p.db.QueryRowContext(ctx, `INSERT INTO users (id, email, name, google_sub, google_picture, avatar)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb)
		ON CONFLICT (email) DO UPDATE SET google_sub = EXCLUDED.google_sub, google_picture = EXCLUDED.google_picture
		RETURNING `+userCols, newID, email, name, sub, picture, avatarJSON(a)))
}

func (p *Postgres) UpdateProfile(ctx context.Context, id, name string, a room.Avatar) (User, error) {
	return scanUser(p.db.QueryRowContext(ctx, `UPDATE users SET name = $2, avatar = $3::jsonb WHERE id = $1 RETURNING `+userCols,
		id, name, avatarJSON(a)))
}
