// Package auth signs and checks session tokens, verifies Google sign-ins and hashes passwords.
package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/api/idtoken"
)

var ErrUnauthorized = errors.New("please sign in again")

const tokenTTL = 60 * 24 * time.Hour

type Auth struct {
	secret         []byte
	googleClientID string
}

func New(secret, googleClientID string) *Auth {
	return &Auth{secret: []byte(secret), googleClientID: googleClientID}
}

func (a *Auth) GoogleClientID() string { return a.googleClientID }

// Sign issues a session token for a user; checking it later needs no database call.
func (a *Auth) Sign(userID string) (string, error) {
	now := time.Now()

	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: userID, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(tokenTTL)),
	}).SignedString(a.secret)
}

// Verify returns the user ID inside a valid token.
func (a *Auth) Verify(token string) (string, error) {
	claims := &jwt.RegisteredClaims{}

	t, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return a.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !t.Valid || claims.Subject == "" {
		return "", ErrUnauthorized
	}

	return claims.Subject, nil
}

type GoogleProfile struct {
	Sub, Email, Name, Picture string
}

// VerifyGoogle checks a Google Identity Services credential; Google's keys are cached by idtoken.
func (a *Auth) VerifyGoogle(ctx context.Context, credential string) (GoogleProfile, error) {
	if a.googleClientID == "" {
		return GoogleProfile{}, errors.New("Google sign-in is not set up on this server")
	}

	p, err := idtoken.Validate(ctx, credential, a.googleClientID)
	if err != nil {
		return GoogleProfile{}, ErrUnauthorized
	}

	str := func(k string) string { s, _ := p.Claims[k].(string); return s }
	if verified, _ := p.Claims["email_verified"].(bool); !verified {
		return GoogleProfile{}, errors.New("your Google email is not verified")
	}

	return GoogleProfile{Sub: p.Subject, Email: strings.ToLower(str("email")), Name: str("name"), Picture: str("picture")}, nil
}

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func CheckPassword(hash, pw string) bool {
	return hash != "" && bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

type ctxKey struct{}

// Middleware reads "Authorization: Bearer <token>" and puts the user ID on the request context.
func (a *Auth) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
				if id, err := a.Verify(strings.TrimPrefix(h, "Bearer ")); err == nil {
					r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, id))
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

// UserID is the signed-in user on this request, or "".
func UserID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}
