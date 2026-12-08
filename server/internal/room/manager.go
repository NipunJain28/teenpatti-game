package room

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"sync"
	"time"

	"teenpatti/internal/engine"
)

// Manager owns every live room in this process.
type Manager struct {
	mu    sync.Mutex
	rooms map[string]*Room
	store Store
	w     *Writer
	log   Logger

	dbSweptAt time.Time // only the sweep goroutine touches it
}

// NewManager with a nil store keeps rooms in memory only (tests, no DB configured).
func NewManager(store Store, log Logger) *Manager {
	m := &Manager{rooms: map[string]*Room{}, store: store, log: log}
	if store != nil {
		m.w = NewWriter(store, log, 150*time.Millisecond)
	}

	return m
}

// Close flushes queued writes; call on shutdown.
func (m *Manager) Close() {
	if m.w != nil {
		m.w.Close()
	}
}

func CryptoRng(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err)
	}

	return int(v.Int64())
}

func randomID(bytes int) string {
	b := make([]byte, bytes)
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}

const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func newCode() string {
	b := make([]byte, 6)
	for i := range b {
		b[i] = codeAlphabet[CryptoRng(len(codeAlphabet))]
	}

	return string(b)
}

func normalizeCode(c string) string {
	return strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(c)), "TP-")
}

// Session ties one socket to a member of a room.
type Session struct {
	Room   *Room
	Member string
}

func (m *Manager) Create(c Conn, title string, u User) (*Session, error) {
	r := &Room{Title: strings.TrimSpace(title), Status: StatusLobby, Config: DefaultConfig(), NextVariant: engine.Classic}
	if r.Title == "" {
		r.Title = "Teen Patti game"
	}

	r.attach(m.w, m.log, CryptoRng)

	// The code comes first: the creator's buy-in and join message are recorded under it.
	m.mu.Lock()
	for r.Code == "" || m.rooms[r.Code] != nil {
		r.Code = newCode()
	}
	m.rooms[r.Code] = r
	m.mu.Unlock()

	r.mu.Lock()
	defer r.mu.Unlock()

	mem, err := r.addMember(u)
	if err != nil {
		m.mu.Lock()
		delete(m.rooms, r.Code)
		m.mu.Unlock()

		return nil, err
	}

	r.AdminID = mem.ID

	return r.connect(c, mem), nil
}

// Ended reports whether a room still in memory has ended; it's cheap and never touches the database.
func (m *Manager) Ended(code string) bool {
	m.mu.Lock()
	r := m.rooms[code]
	m.mu.Unlock()

	if r == nil {
		return false
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	return r.Status == StatusEnded
}

func (m *Manager) get(code string) (*Room, error) {
	code = normalizeCode(code)

	m.mu.Lock()
	defer m.mu.Unlock()

	if r := m.rooms[code]; r != nil {
		return r, nil
	}

	if m.store == nil {
		return nil, fail("no room with code %s", code)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	snap, err := m.store.LoadRoom(ctx, code)
	if errors.Is(err, ErrNotFound) {
		return nil, fail("no room with code %s", code)
	}

	if err != nil {
		return nil, err
	}

	r := &Room{}
	if err := json.Unmarshal([]byte(snap), r); err != nil {
		return nil, err
	}

	r.attach(m.w, m.log, CryptoRng)
	m.rooms[code] = r

	r.mu.Lock()
	r.armTimer()
	r.mu.Unlock()

	return r, nil
}

// Join adds a signed-in user to a room, or reconnects them if they are already in it.
func (m *Manager) Join(c Conn, code string, u User) (*Session, error) {
	r, err := m.get(code)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if mem := r.member(u.ID); mem != nil {
		mem.Name, mem.Avatar = u.Name, u.Avatar
		if mem.Left && r.Status != StatusEnded {
			mem.Left, mem.SittingOut = false, false
			r.system(mem.Name + " is back in the game")
		}

		return r.connect(c, mem), nil
	}

	if r.Status == StatusEnded {
		return nil, fail("this game has ended")
	}

	mem, err := r.addMember(u)
	if err != nil {
		return nil, err
	}

	return r.connect(c, mem), nil
}

func (r *Room) connect(c Conn, mem *Member) *Session {
	if r.conns[mem.ID] == nil {
		r.conns[mem.ID] = map[Conn]bool{}
	}

	r.conns[mem.ID][c] = true
	mem.connected++

	_ = c.Send(Out{T: "welcome", You: mem.ID, Code: r.Code, History: r.Chat})
	r.broadcast()

	return &Session{Room: r, Member: mem.ID}
}

// Leave drops one socket; the seat stays and the turn timer packs the player if needed.
func (s *Session) Leave(c Conn) {
	r := s.Room

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.conns[s.Member][c] {
		delete(r.conns[s.Member], c)

		if mem := r.member(s.Member); mem != nil {
			mem.connected--
		}
	}

	r.broadcast()
}
