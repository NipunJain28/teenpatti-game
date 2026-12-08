package handler

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gofr.dev/pkg/gofr"
	"golang.org/x/sync/errgroup"

	"teenpatti/internal/auth"
	"teenpatti/internal/room"
	"teenpatti/internal/store"
)

// apiError carries an HTTP status GoFr uses for the response.
type apiError struct {
	status int
	msg    string
}

func (e apiError) Error() string   { return e.msg }
func (e apiError) StatusCode() int { return e.status }

func badRequest(format string, a ...any) error {
	return apiError{http.StatusBadRequest, fmt.Sprintf(format, a...)}
}

func notFound(what string) error { return apiError{http.StatusNotFound, what + " not found"} }

var errUnauthorized = apiError{http.StatusUnauthorized, auth.ErrUnauthorized.Error()}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}

// Characters are drawn by the web app; the server only checks the id and colour.
const characterCount = 16

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func defaultAvatar() room.Avatar {
	return room.Avatar{Kind: "character", Character: fmt.Sprintf("c%02d", 1+int(time.Now().UnixNano()%characterCount)), Color: "#f2b84b"}
}

type session struct {
	Token string     `json:"token"`
	User  store.User `json:"user"`
}

func (h *Handler) issue(u store.User) (any, error) {
	tok, err := h.auth.Sign(u.ID)
	if err != nil {
		return nil, err
	}

	return session{Token: tok, User: u}, nil
}

func cleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > 24 {
		return "", badRequest("enter a name of up to 24 letters")
	}

	return name, nil
}

type signupReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

func (h *Handler) Signup(ctx *gofr.Context) (any, error) {
	var req signupReq
	if err := ctx.Bind(&req); err != nil {
		return nil, badRequest("bad request")
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, badRequest("enter a valid email")
	}

	if len(req.Password) < 8 || len(req.Password) > 72 {
		return nil, badRequest("passwords are 8–72 characters")
	}

	name, err := cleanName(req.Name)
	if err != nil {
		return nil, err
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	u, err := h.users.CreateUser(ctx, newID(), email, name, hash, defaultAvatar())
	if errors.Is(err, store.ErrEmailTaken) {
		return nil, apiError{http.StatusConflict, err.Error()}
	}

	if err != nil {
		return nil, err
	}

	return h.issue(u)
}

func (h *Handler) Login(ctx *gofr.Context) (any, error) {
	var req signupReq
	if err := ctx.Bind(&req); err != nil {
		return nil, badRequest("bad request")
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !h.logins.Allow(email, time.Now()) {
		return nil, apiError{http.StatusTooManyRequests, "too many attempts, try again in 15 minutes"}
	}

	u, err := h.users.UserByEmail(ctx, email)
	if err != nil && !errors.Is(err, room.ErrNotFound) {
		return nil, err
	}

	if err != nil || !auth.CheckPassword(u.PasswordHash(), req.Password) {
		return nil, apiError{http.StatusUnauthorized, "wrong email or password"}
	}

	return h.issue(u)
}

func (h *Handler) Google(ctx *gofr.Context) (any, error) {
	var req struct {
		Credential string `json:"credential"`
	}
	if err := ctx.Bind(&req); err != nil || req.Credential == "" {
		return nil, badRequest("bad request")
	}

	g, err := h.auth.VerifyGoogle(ctx, req.Credential)
	if err != nil {
		return nil, apiError{http.StatusUnauthorized, err.Error()}
	}

	name, err := cleanName(g.Name)
	if err != nil {
		name = strings.Split(g.Email, "@")[0]
	}

	a := room.Avatar{Kind: "google", URL: g.Picture}
	if g.Picture == "" {
		a = defaultAvatar()
	}

	u, err := h.users.UpsertGoogle(ctx, newID(), g.Sub, g.Email, name, g.Picture, a)
	if err != nil {
		return nil, err
	}

	return h.issue(u)
}

func (h *Handler) Config(*gofr.Context) (any, error) {
	return map[string]any{"googleClientId": h.auth.GoogleClientID(), "characters": characterCount}, nil
}

func (h *Handler) me(ctx *gofr.Context) (store.User, error) {
	id := auth.UserID(ctx)
	if id == "" {
		return store.User{}, errUnauthorized
	}

	u, err := h.users.UserByID(ctx, id)
	if errors.Is(err, room.ErrNotFound) {
		return u, errUnauthorized
	}

	return u, err
}

func (h *Handler) Me(ctx *gofr.Context) (any, error) { return h.me(ctx) }

func (h *Handler) UpdateMe(ctx *gofr.Context) (any, error) {
	u, err := h.me(ctx)
	if err != nil {
		return nil, err
	}

	var req struct {
		Name   string      `json:"name"`
		Avatar room.Avatar `json:"avatar"`
	}
	if err := ctx.Bind(&req); err != nil {
		return nil, badRequest("bad request")
	}

	name, err := cleanName(req.Name)
	if err != nil {
		return nil, err
	}

	a := req.Avatar
	switch a.Kind {
	case "character":
		var n int
		if _, err := fmt.Sscanf(a.Character, "c%02d", &n); err != nil || n < 1 || n > characterCount || !hexColor.MatchString(a.Color) {
			return nil, badRequest("pick a character and colour")
		}

		a.URL = ""
	case "google":
		if u.GooglePicture == "" {
			return nil, badRequest("sign in with Google to use your Google photo")
		}

		a = room.Avatar{Kind: "google", URL: u.GooglePicture}
	case "upload":
		if !strings.HasPrefix(h.media.Key(a.URL), "avatars/"+u.ID+"/") {
			return nil, badRequest("upload a photo first")
		}

		a = room.Avatar{Kind: "upload", URL: a.URL}
	default:
		return nil, badRequest("unknown avatar type")
	}

	nu, err := h.users.UpdateProfile(ctx, u.ID, name, a)
	if err == nil {
		h.dropOldPhoto(u.Avatar, nu.Avatar)
	}

	return nu, err
}

// dropOldPhoto deletes a replaced upload in the background; a leftover file is harmless.
func (h *Handler) dropOldPhoto(old, cur room.Avatar) {
	key := h.media.Key(old.URL)
	if old.Kind != "upload" || key == "" || old.URL == cur.URL {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		_ = h.media.Delete(ctx, key)
	}()
}

const maxAvatarBytes = 300 << 10

func (h *Handler) UploadAvatar(ctx *gofr.Context) (any, error) {
	u, err := h.me(ctx)
	if err != nil {
		return nil, err
	}

	var req struct {
		Data string `json:"data"`
		Mime string `json:"mime"`
	}
	if err := ctx.Bind(&req); err != nil {
		return nil, badRequest("bad request")
	}

	switch req.Mime {
	case "image/webp", "image/jpeg", "image/png":
	default:
		return nil, badRequest("use a PNG, JPEG or WebP image")
	}

	data, err := base64.StdEncoding.DecodeString(req.Data)
	if err != nil || len(data) == 0 || len(data) > maxAvatarBytes {
		return nil, badRequest("photos can be up to 300 KB")
	}

	if http.DetectContentType(data) != req.Mime && !(req.Mime == "image/webp" && strings.HasPrefix(string(data[:min(12, len(data))]), "RIFF")) {
		return nil, badRequest("that file is not the image type it claims")
	}

	ext := map[string]string{"image/webp": "webp", "image/jpeg": "jpg", "image/png": "png"}[req.Mime]

	url, err := h.media.Put(ctx, fmt.Sprintf("avatars/%s/%s.%s", u.ID, newID(), ext), req.Mime, data)
	if err != nil {
		return nil, err
	}

	nu, err := h.users.UpdateProfile(ctx, u.ID, u.Name, room.Avatar{Kind: "upload", URL: url})
	if err == nil {
		h.dropOldPhoto(u.Avatar, nu.Avatar)
	}

	return nu, err
}

// FirstGames is how many games the profile carries; the rest load in pages of GamesPage.
const (
	FirstGames = 5
	GamesPage  = 10
)

type profile struct {
	User        store.User        `json:"user"`
	Stats       store.Stats       `json:"stats"`
	Games       []store.Game      `json:"games"`
	Leaderboard []store.LeaderRow `json:"leaderboard"`
}

// Profile runs its three queries in parallel.
func (h *Handler) Profile(ctx *gofr.Context) (any, error) {
	u, err := h.me(ctx)
	if err != nil {
		return nil, err
	}

	p := profile{User: u}
	g, gctx := errgroup.WithContext(context.Context(ctx))

	g.Go(func() (err error) { p.Stats, err = h.users.Stats(gctx, u.ID); return })
	g.Go(func() (err error) { p.Games, err = h.games(gctx, u.ID, 0, FirstGames); return })
	g.Go(func() (err error) { p.Leaderboard, err = h.users.Leaderboard(gctx, u.ID); return })

	return p, g.Wait()
}

// Games pages through older games: GET /api/me/games?offset=N.
func (h *Handler) Games(ctx *gofr.Context) (any, error) {
	u, err := h.me(ctx)
	if err != nil {
		return nil, err
	}

	offset, _ := strconv.Atoi(ctx.Param("offset"))
	if offset < 0 {
		offset = 0
	}

	return h.games(ctx, u.ID, offset, GamesPage)
}

// games corrects games that ended in memory moments ago but whose end isn't written yet.
func (h *Handler) games(ctx context.Context, userID string, offset, limit int) ([]store.Game, error) {
	gs, err := h.users.Games(ctx, userID, offset, limit)
	if err != nil {
		return nil, err
	}

	out := gs[:0]

	for _, g := range gs {
		if g.Live && h.rooms.Ended(g.Room) {
			g.Live = false
		}

		if g.Live || g.RoundsPlayed > 0 {
			out = append(out, g)
		}
	}

	return out, nil
}
