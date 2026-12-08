// Command smoke plays real rounds against a running server and reports move latency.
//
//	go run ./cmd/smoke -url http://localhost:8000 -moves 500
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type msg = map[string]any

type client struct {
	name  string
	token string
	id    string
	ws    *websocket.Conn

	mu    sync.Mutex
	state msg
	acks  map[string]chan msg
	seq   int
}

func post(base, path string, body any) msg {
	b, _ := json.Marshal(body)

	resp, err := http.Post(base+path, "application/json", bytes.NewReader(b))
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()

	var out msg
	_ = json.NewDecoder(resp.Body).Decode(&out)

	if resp.StatusCode >= 300 {
		log.Fatalf("%s: %d %v", path, resp.StatusCode, out)
	}

	return out["data"].(msg)
}

func signup(base, name string) *client {
	email := fmt.Sprintf("%s-%d@smoke.test", strings.ToLower(name), time.Now().UnixNano())
	s := post(base, "/api/auth/signup", msg{"email": email, "password": "smoke-pass-123", "name": name})

	return &client{name: name, token: s["token"].(string), id: s["user"].(msg)["id"].(string), acks: map[string]chan msg{}}
}

func (c *client) connect(base string, read bool) {
	u, _ := url.Parse(base)
	u.Scheme = strings.Replace(u.Scheme, "http", "ws", 1)
	u.Path = "/ws"

	ws, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		log.Fatal(err)
	}

	c.ws = ws
	if read {
		go c.readLoop()
	}
}

func (c *client) readLoop() {
	for {
		_, b, err := c.ws.ReadMessage()
		if err != nil {
			return
		}

		var m msg
		if json.Unmarshal(b, &m) != nil {
			continue
		}

		c.mu.Lock()
		switch m["t"] {
		case "state":
			c.state = m["room"].(msg)
		case "ack", "error":
			if id, _ := m["id"].(string); c.acks[id] != nil {
				c.acks[id] <- m
				delete(c.acks, id)
			}
		}
		c.mu.Unlock()
	}
}

// send waits for the ack and returns the round trip time.
func (c *client) send(m msg) (msg, time.Duration) {
	c.mu.Lock()
	c.seq++
	id := fmt.Sprint(c.seq)
	ch := make(chan msg, 1)
	c.acks[id] = ch
	c.mu.Unlock()

	m["id"] = id
	start := time.Now()

	if err := c.ws.WriteJSON(m); err != nil {
		log.Fatal(err)
	}

	select {
	case r := <-ch:
		return r, time.Since(start)
	case <-time.After(5 * time.Second):
		log.Fatalf("%s: no reply to %v", c.name, m)
	}

	return nil, 0
}

func (c *client) must(m msg) time.Duration {
	r, d := c.send(m)
	if r["t"] == "error" {
		log.Fatalf("%s %v: %v", c.name, m, r["error"])
	}

	return d
}

func (c *client) round() msg {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.state == nil || c.state["round"] == nil {
		return nil
	}

	return c.state["round"].(msg)
}

func pct(d []time.Duration, p float64) time.Duration {
	return d[min(len(d)-1, int(float64(len(d))*p))]
}

func main() {
	base := flag.String("url", "http://localhost:8000", "server base URL")
	moves := flag.Int("moves", 300, "moves to time")
	join := flag.String("join", "", "room code: join with bots that play their turns, for testing the UI")
	bots := flag.Int("bots", 2, "number of bots with -join")
	flag.Parse()

	if *join != "" {
		runBots(*base, *join, *bots)
		return
	}

	names := []string{"Ram", "Ankit", "Kiran", "Priya"}
	players := make([]*client, len(names))

	for i, n := range names {
		players[i] = signup(*base, n)
		players[i].connect(*base, true)
		players[i].must(msg{"t": "auth", "token": players[i].token})
	}

	admin := players[0]
	admin.must(msg{"t": "create", "title": "Smoke game"})
	time.Sleep(50 * time.Millisecond)

	code := admin.state["code"].(string)
	for _, p := range players[1:] {
		p.must(msg{"t": "join", "code": code})
	}

	// A player on a dead connection: joins, then never reads again.
	slow := signup(*base, "Slowpoke")
	slow.connect(*base, false)
	_ = slow.ws.WriteJSON(msg{"t": "auth", "token": slow.token, "id": "1"})
	_ = slow.ws.WriteJSON(msg{"t": "join", "code": code, "id": "2"})

	admin.must(msg{"t": "config", "config": msg{
		"denoms": []msg{{"value": 1, "count": 10}, {"value": 5, "count": 5}, {"value": 10, "count": 5}},
		"boot":   5, "potLimit": 1000, "loanLimit": 100000, "autoApproveLoans": true,
		"variantMode": "classic", "turnSeconds": 2,
	}})
	admin.must(msg{"t": "start"})

	var lat []time.Duration

	byID := map[string]*client{}
	for _, p := range players {
		byID[p.id] = p
	}

	rounds := 0

	for len(lat) < *moves {
		time.Sleep(2 * time.Millisecond)

		rd := admin.round()
		if rd == nil {
			continue
		}

		switch rd["phase"] {
		case "boot":
			for _, p := range players {
				if lg := p.round(); lg != nil && lg["legal"].(msg)["bootDue"].(float64) > 0 {
					r, d := p.send(msg{"t": "act", "act": "boot", "pay": true})
					if r["t"] == "error" { // out of coins: borrow from the Bank like a player would
						p.must(msg{"t": "loan", "amount": 200})
						d = p.must(msg{"t": "act", "act": "boot", "pay": true})
					}

					lat = append(lat, d)
				}
			}
		case "betting":
			p := byID[rd["turn"].(string)]
			if p == nil {
				continue // the slow player's turn: the server's timer packs them
			}

			lg := p.round()
			if lg == nil || lg["turn"] != p.id {
				continue
			}

			act := msg{"t": "act", "act": "chaal"}
			if !lg["legal"].(msg)["myTurn"].(bool) {
				continue
			}

			if r, d := p.send(act); r["t"] == "ack" {
				lat = append(lat, d)
			} else if strings.Contains(fmt.Sprint(r["error"]), "needs") {
				lat = append(lat, p.must(msg{"t": "act", "act": "pack"}))
			}
		case "ended":
			rounds++

			for admin.round() != nil && admin.round()["phase"] == "ended" {
				time.Sleep(20 * time.Millisecond)
			}
		}
	}

	lat = lat[:*moves]
	sort.Slice(lat, func(a, b int) bool { return lat[a] < lat[b] })

	fmt.Printf("moves %d over %d finished rounds (one player never reading)\n", len(lat), rounds)
	fmt.Printf("round trip  p50 %v  p95 %v  p99 %v  max %v\n", pct(lat, .5), pct(lat, .95), pct(lat, .99), lat[len(lat)-1])

	time.Sleep(500 * time.Millisecond) // let the background writer flush

	req, _ := http.NewRequest(http.MethodGet, *base+"/api/me/profile", nil)
	req.Header.Set("Authorization", "Bearer "+admin.token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()

	var prof msg
	_ = json.NewDecoder(resp.Body).Decode(&prof)
	d := prof["data"].(msg)
	b, _ := json.Marshal(msg{"stats": d["stats"], "games": len(d["games"].([]any)), "leaderboard": len(d["leaderboard"].([]any))})
	fmt.Printf("profile %s\nroom %s\n", b, code)
}

// runBots joins a room and plays every bot turn: pays boots, sees on round 2+, chaals, accepts side shows.
func runBots(base, code string, n int) {
	names := []string{"Ankit", "Kiran", "Priya", "Sahil", "Dev", "Nipun"}

	var bots []*client

	for i := range min(n, len(names)) {
		b := signup(base, names[i])
		b.connect(base, true)
		b.must(msg{"t": "auth", "token": b.token})
		b.must(msg{"t": "join", "code": code})
		bots = append(bots, b)
	}

	fmt.Printf("%d bots in room %s — Ctrl-C to stop\n", len(bots), code)

	for {
		time.Sleep(700 * time.Millisecond)

		for _, b := range bots {
			rd := b.round()
			if rd == nil {
				continue
			}

			lg := rd["legal"].(msg)

			switch {
			case lg["bootDue"].(float64) > 0:
				if r, _ := b.send(msg{"t": "act", "act": "boot", "pay": true}); r["t"] == "error" {
					b.send(msg{"t": "loan", "amount": 100})
				}
			case lg["replySideShowFrom"] != "":
				b.send(msg{"t": "act", "act": "sideshowReply", "accept": true})
			case lg["myTurn"].(bool):
				if lg["canSee"].(bool) && time.Now().UnixNano()%3 == 0 {
					b.send(msg{"t": "act", "act": "see"})
				}

				if r, _ := b.send(msg{"t": "act", "act": "chaal"}); r["t"] == "error" {
					b.send(msg{"t": "act", "act": "pack"})
				}
			}
		}
	}
}
