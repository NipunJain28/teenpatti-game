// Package handler wires GoFr routes to rooms, accounts and profiles.
package handler

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // coturn's REST auth is defined with HMAC-SHA1
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"gofr.dev/pkg/gofr"
	gows "gofr.dev/pkg/gofr/websocket"

	"teenpatti/internal/auth"
	"teenpatti/internal/limit"
	"teenpatti/internal/media"
	"teenpatti/internal/room"
	"teenpatti/internal/store"
)

// Users is the account store the handlers need.
type Users interface {
	UserByID(ctx context.Context, id string) (store.User, error)
	UserByEmail(ctx context.Context, email string) (store.User, error)
	CreateUser(ctx context.Context, id, email, name, passwordHash string, a room.Avatar) (store.User, error)
	UpsertGoogle(ctx context.Context, newID, sub, email, name, picture string, a room.Avatar) (store.User, error)
	UpdateProfile(ctx context.Context, id, name string, a room.Avatar) (store.User, error)
	Games(ctx context.Context, userID string, offset, limit int) ([]store.Game, error)
	Stats(ctx context.Context, userID string) (store.Stats, error)
	Leaderboard(ctx context.Context, userID string) ([]store.LeaderRow, error)
}

type Handler struct {
	rooms *room.Manager
	users Users
	auth  *auth.Auth
	media media.Store
	// logins caps password attempts per email, on top of the per-IP cap on /api/auth.
	logins *limit.Limiter

	mu       sync.Mutex
	sessions map[*gows.Connection]*connState
}

func New(rooms *room.Manager, users Users, a *auth.Auth, m media.Store) *Handler {
	return &Handler{rooms: rooms, users: users, auth: a, media: m, logins: limit.New(10, 15*time.Minute), sessions: map[*gows.Connection]*connState{}}
}

type connState struct {
	sock *socket
	user *room.User
	sess *room.Session
}

const sendQueue = 256

// socket gives every connection its own queue and writer, so a slow phone never blocks a room.
type socket struct {
	c      *gows.Connection
	mu     sync.Mutex
	out    chan []byte
	closed bool
}

func newSocket(c *gows.Connection) *socket {
	s := &socket{c: c, out: make(chan []byte, sendQueue)}
	go s.write()

	return s
}

func (s *socket) write() {
	for b := range s.out {
		_ = s.c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		err := s.c.WriteMessage(gows.TextMessage, b)
		// GoFr writes acks on this conn too; a stale deadline would fail them.
		_ = s.c.SetWriteDeadline(time.Time{})

		if err != nil {
			_ = s.c.Conn.Close()
			s.close()

			for range s.out { //nolint:revive // drain so senders never block
			}

			return
		}
	}
}

func (s *socket) Send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return errClosed
	}

	select {
	case s.out <- b:
		return nil
	default:
		// The client is too far behind; drop it and let it reconnect for a fresh state.
		s.closed = true
		close(s.out)
		_ = s.c.Conn.Close()

		return errClosed
	}
}

func (s *socket) close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.closed {
		s.closed = true
		close(s.out)
	}
}

var errClosed = errors.New("connection closed")

func (h *Handler) state(c *gows.Connection) *connState {
	h.mu.Lock()
	defer h.mu.Unlock()

	st := h.sessions[c]
	if st == nil {
		st = &connState{sock: newSocket(c)}
		h.sessions[c] = st
	}

	return st
}

func (h *Handler) drop(c *gows.Connection) {
	h.mu.Lock()
	st := h.sessions[c]
	delete(h.sessions, c)
	h.mu.Unlock()

	if st == nil {
		return
	}

	if st.sess != nil {
		st.sess.Leave(st.sock)
	}

	st.sock.close()
}

// WS is called by GoFr once per incoming message; GoFr writes the returned ack/error back.
func (h *Handler) WS(ctx *gofr.Context) (any, error) {
	c, ok := ctx.Request.(*gows.Connection)
	if !ok {
		return nil, gows.ErrorConnection
	}

	st := h.state(c)

	var in room.In
	if err := ctx.Bind(&in); err != nil {
		var syntax *json.SyntaxError

		var typ *json.UnmarshalTypeError

		if errors.As(err, &syntax) || errors.As(err, &typ) {
			return room.Out{T: "error", Error: "bad message"}, nil
		}

		// Read failed: the socket is gone. Close it so GoFr's loop stops too.
		h.drop(c)
		_ = c.Conn.Close()

		// GoFr's read loop only stops on errors it recognises, such as net.ErrClosed.
		return nil, fmt.Errorf("%w: %w", net.ErrClosed, err)
	}

	return h.dispatch(ctx, st, in), nil
}

func (h *Handler) dispatch(ctx context.Context, st *connState, in room.In) room.Out {
	ack := room.Out{T: "ack", ID: in.ID}

	if in.T == "ping" {
		return ack
	}

	if in.T == "auth" {
		uid, err := h.auth.Verify(in.Token)
		if err != nil {
			return room.Out{T: "error", ID: in.ID, Error: err.Error(), Reason: "auth"}
		}

		u, err := h.users.UserByID(ctx, uid)
		if err != nil {
			return room.Out{T: "error", ID: in.ID, Error: auth.ErrUnauthorized.Error(), Reason: "auth"}
		}

		ru := u.RoomUser()
		st.user = &ru

		return ack
	}

	if st.user == nil {
		return room.Out{T: "error", ID: in.ID, Error: "sign in first", Reason: "auth"}
	}

	var err error

	switch in.T {
	case "create", "join":
		if st.sess != nil {
			st.sess.Leave(st.sock)
			st.sess = nil
		}

		var sess *room.Session
		if in.T == "create" {
			sess, err = h.rooms.Create(st.sock, in.Title, *st.user)
		} else {
			sess, err = h.rooms.Join(st.sock, in.Code, *st.user)
		}

		if err == nil {
			st.sess = sess
		}
	default:
		if st.sess == nil {
			return room.Out{T: "error", ID: in.ID, Error: "join a room first"}
		}

		if in.T == "voice" {
			err = h.voice(ctx, st.sess, in)
		} else {
			err = st.sess.Room.Handle(st.sess.Member, in)
		}
	}

	if err != nil {
		return room.Out{T: "error", ID: in.ID, Error: err.Error()}
	}

	return ack
}

var audioExt = map[string]string{"audio/webm": "webm", "audio/ogg": "ogg", "audio/mp4": "m4a", "audio/mpeg": "mp3", "audio/aac": "aac"}

// voice uploads a clip to media storage, then posts its link to the room chat.
func (h *Handler) voice(ctx context.Context, sess *room.Session, in room.In) error {
	data, err := room.VoiceClip(in)
	if err != nil {
		return err
	}

	mime, _, _ := strings.Cut(in.Mime, ";")

	ext, ok := audioExt[mime]
	if !ok {
		return errors.New("that audio format is not supported")
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	url, err := h.media.Put(ctx, fmt.Sprintf("voice/%s/%s.%s", sess.Room.Code, newID(), ext), mime, data)
	if err != nil {
		return errors.New("could not send that voice note, try again")
	}

	return sess.Room.PostVoice(sess.Member, url, in.Secs)
}

// ICE returns STUN/TURN servers for the live mic. With a secret it issues coturn REST credentials
// that expire after a day, so leaked ones are short-lived; otherwise it serves the static pair.
func ICE(urls, user, pass, secret string) gofr.Handler {
	var turn []string

	for _, u := range strings.Split(urls, ",") {
		if u = strings.TrimSpace(u); u != "" {
			turn = append(turn, u)
		}
	}

	return func(ctx *gofr.Context) (any, error) {
		servers := []map[string]any{{"urls": []string{"stun:stun.l.google.com:19302"}}}

		switch {
		case len(turn) == 0:
		case secret != "":
			uid := auth.UserID(ctx)
			if uid == "" {
				return nil, errUnauthorized
			}

			name, cred := TurnCredential(secret, uid, time.Now().Add(turnTTL))
			servers = append(servers, map[string]any{"urls": turn, "username": name, "credential": cred})
		default:
			servers = append(servers, map[string]any{"urls": turn, "username": user, "credential": pass})
		}

		return map[string]any{"iceServers": servers}, nil
	}
}

const turnTTL = 24 * time.Hour

// TurnCredential follows coturn's use-auth-secret scheme: username "<expiry>:<user>", password HMAC-SHA1 of it.
func TurnCredential(secret, userID string, expires time.Time) (string, string) {
	name := fmt.Sprintf("%d:%s", expires.Unix(), userID)
	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write([]byte(name))

	return name, base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
