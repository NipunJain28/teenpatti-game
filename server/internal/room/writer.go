package room

import (
	"context"
	"sync"
	"time"
)

// Writer moves every database write off the game's hot path: moves touch memory only, and this
// goroutine batches money rows and chat, and writes each changed room's latest snapshot once.
type Writer struct {
	store Store
	log   Logger
	delay time.Duration

	mu     sync.Mutex
	dirty  map[*Room]bool
	ledger []LedgerEntry
	chat   []ChatRow
	wake   chan struct{}
	done   chan struct{}
}

type ChatRow struct {
	Room string
	Msg  ChatMsg
}

const maxQueued = 50_000

func NewWriter(store Store, log Logger, delay time.Duration) *Writer {
	w := &Writer{store: store, log: log, delay: delay, dirty: map[*Room]bool{}, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go w.loop()

	return w
}

func (w *Writer) poke() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Writer) markDirty(r *Room) {
	w.mu.Lock()
	w.dirty[r] = true
	w.mu.Unlock()
	w.poke()
}

func (w *Writer) addLedger(e LedgerEntry) {
	w.mu.Lock()
	if len(w.ledger) < maxQueued {
		w.ledger = append(w.ledger, e)
	}
	w.mu.Unlock()
	w.poke()
}

func (w *Writer) addChat(room string, m ChatMsg) {
	w.mu.Lock()
	if len(w.chat) < maxQueued {
		w.chat = append(w.chat, ChatRow{Room: room, Msg: m})
	}
	w.mu.Unlock()
	w.poke()
}

func (w *Writer) loop() {
	for {
		select {
		case <-w.wake:
		case <-w.done:
			w.flush()
			return
		}

		time.Sleep(w.delay) // let a burst of moves collapse into one write
		w.flush()
	}
}

// Flush writes everything queued now; Close flushes and stops the goroutine.
func (w *Writer) Flush() { w.flush() }

func (w *Writer) Close() { close(w.done) }

func (w *Writer) flush() {
	w.mu.Lock()
	dirty, ledger, chat := w.dirty, w.ledger, w.chat
	w.dirty, w.ledger, w.chat = map[*Room]bool{}, nil, nil
	w.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Money rows first: a snapshot never points at data that isn't saved yet.
	if len(ledger) > 0 {
		if err := w.store.AddLedger(ctx, ledger); err != nil {
			w.log.Errorf("ledger write failed (%d rows), will retry: %v", len(ledger), err)
			w.requeue(func() { w.ledger = append(ledger, w.ledger...) })
		}
	}

	if len(chat) > 0 {
		if err := w.store.AddChat(ctx, chat); err != nil {
			w.log.Errorf("chat write failed (%d rows): %v", len(chat), err)
		}
	}

	for r := range dirty {
		snap, err := r.snapshot()
		if err == nil {
			err = w.store.SaveRoom(ctx, snap)
		}

		if err != nil {
			w.log.Errorf("snapshot save failed for room %s, will retry: %v", snap.Code, err)
			w.requeue(func() { w.dirty[r] = true })
		}
	}
}

func (w *Writer) requeue(f func()) {
	w.mu.Lock()
	f()
	w.mu.Unlock()

	time.AfterFunc(2*time.Second, w.poke)
}
