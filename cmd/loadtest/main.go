// Command loadtest plays games against a running server with many simulated players and reports how
// quickly it answers. It registers users named load_*, so run it on a disposable database only.
//
// Every player sends its own X-Forwarded-For address: start the server with TRUST_PROXY=1, otherwise the
// limits per IP address stop the test.
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Mupk0/cardsGo/internal/game"
	"github.com/gorilla/websocket"
)

type options struct {
	server      *url.URL
	players     int
	duration    time.Duration
	think       time.Duration
	maxP95      time.Duration
	allowRemote bool
}

func main() {
	var o options
	server := flag.String("url", "http://127.0.0.1:8080", "server address")
	flag.IntVar(&o.players, "players", 40, "number of simulated players")
	flag.DurationVar(&o.duration, "duration", 30*time.Second, "how long to play after everybody is connected")
	flag.DurationVar(&o.think, "think", 100*time.Millisecond, "pause before every move")
	flag.DurationVar(&o.maxP95, "max-p95", 0, "fail if 95% of moves are not answered within this time (0: no limit)")
	flag.BoolVar(&o.allowRemote, "allow-remote", false, "allow a server that is not on this computer")
	flag.Parse()

	var err error
	if o.server, err = url.Parse(*server); err == nil {
		err = run(o)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "loadtest:", err)
		os.Exit(1)
	}
}

func isLocal(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func run(o options) error {
	if !o.allowRemote && !isLocal(o.server.Hostname()) {
		return fmt.Errorf("%s is not local; the test creates users and games there, pass -allow-remote if that is intended", o.server.Host)
	}
	if o.players < 2 || o.players > 60000 {
		return errors.New("-players must be between 2 and 60000")
	}

	s := &stats{times: make(map[string][]time.Duration), errors: make(map[string]int)}
	conns := connectAll(o, s)
	defer func() {
		for _, c := range conns {
			_ = c.ws.Close()
		}
	}()
	if len(conns) < 2 {
		s.report(0)
		return errors.New("could not connect the players")
	}

	fmt.Printf("%d players connected, playing for %s\n", len(conns), o.duration)
	ctx, cancel := context.WithTimeout(context.Background(), o.duration)
	defer cancel()
	var wg sync.WaitGroup
	for _, p := range conns {
		wg.Go(func() { p.play(ctx, o.think, s) })
	}
	wg.Wait()

	s.report(o.duration)
	moves := s.times["move"]
	switch p95 := percentile(moves, 95); {
	case len(s.errors) > 0:
		return errors.New("there were errors")
	case len(moves) == 0:
		return errors.New("no moves were made")
	case o.maxP95 > 0 && p95 > o.maxP95:
		return fmt.Errorf("p95 of moves is %s, the limit is %s", p95, o.maxP95)
	}
	return nil
}

type player struct {
	id string
	ws *websocket.Conn
}

// connectAll registers the players, several at a time: hashing passwords is slow by design.
func connectAll(o options, s *stats) []*player {
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		players []*player
		slots   = make(chan struct{}, 8)
		run     = strings.ToLower(rand.Text()[:6])
	)
	for i := range o.players {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			p, err := connect(o.server, fmt.Sprintf("load_%s_%d", run, i), fmt.Sprintf("10.1.%d.%d", i/250, i%250+1), s)
			if err != nil {
				s.fail("connect: " + err.Error())
				return
			}
			mu.Lock()
			defer mu.Unlock()
			players = append(players, p)
		})
	}
	wg.Wait()
	return players
}

func connect(server *url.URL, username, ip string, s *stats) (*player, error) {
	body, err := json.Marshal(map[string]string{"username": username, "password": rand.Text()})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, server.JoinPath("/api/register").String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", ip)
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	var reply struct {
		Data struct {
			Token  string `json:"token"`
			UserID string `json:"user_id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil || reply.Data.Token == "" {
		return nil, fmt.Errorf("register: %s", resp.Status)
	}
	s.add("register", time.Since(start))

	ws := *server
	ws.Scheme = strings.Replace(server.Scheme, "http", "ws", 1)
	header := http.Header{"Authorization": {"Bearer " + reply.Data.Token}, "X-Forwarded-For": {ip}}
	start = time.Now()
	conn, wsResp, err := websocket.DefaultDialer.Dial(ws.JoinPath("/ws").String(), header)
	if err != nil {
		if wsResp != nil {
			return nil, fmt.Errorf("websocket: %s", wsResp.Status)
		}
		return nil, fmt.Errorf("websocket: %w", err)
	}
	s.add("websocket", time.Since(start))
	return &player{id: reply.Data.UserID, ws: conn}, nil
}

type message struct {
	Type          string            `json:"type"`
	Message       string            `json:"message"`
	Hand          []string          `json:"hand"`
	CurrentPlayer string            `json:"current_player"`
	Phase         game.GamePhase    `json:"phase"`
	TrumpCard     string            `json:"trump_card"`
	Table         map[string]string `json:"table_cards"`
	Pending       []string          `json:"pending_attacks"`
	Finished      bool              `json:"finished"`
	Winner        string            `json:"winner"`
}

// play searches for games and plays them until the context is done.
func (p *player) play(ctx context.Context, think time.Duration, s *stats) {
	stop := context.AfterFunc(ctx, func() { _ = p.ws.SetReadDeadline(time.Now()) })
	defer stop()
	send := func(msg map[string]any) bool {
		if err := p.ws.WriteJSON(msg); err != nil {
			s.fail("write: " + err.Error())
			return false
		}
		return true
	}
	if !send(map[string]any{"type": "set_ready", "ready": true}) {
		return
	}

	var sent time.Time // when the move that is being waited for was sent
	for {
		var msg message
		if err := p.ws.ReadJSON(&msg); err != nil {
			if ctx.Err() == nil {
				s.fail("read: " + err.Error())
			}
			return
		}
		switch {
		case msg.Type == "error":
			s.fail("server: " + msg.Message)
			continue
		case msg.Type != "game_state":
			continue
		}
		if !sent.IsZero() {
			s.add("move", time.Since(sent))
			sent = time.Time{}
		}

		next := map[string]any{"type": "set_ready", "ready": true}
		if msg.Finished {
			s.gameSeen()
		} else if msg.CurrentPlayer == p.id {
			next = chooseMove(&msg)
		} else {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(think):
		}
		if !msg.Finished {
			sent = time.Now()
		}
		if !send(next) {
			return
		}
	}
}

// chooseMove attacks with the lowest card and beats with the lowest suitable one, trumps last.
func chooseMove(msg *message) map[string]any {
	trump := game.GetCardSuit(msg.TrumpCard)
	weight := func(card string) int {
		w := game.CardValueOrder[game.GetCardValue(card)]
		if game.IsTrump(card, trump) {
			w += 100
		}
		return w
	}
	slices.SortFunc(msg.Hand, func(a, b string) int { return cmp.Compare(weight(a), weight(b)) })

	if msg.Phase == game.PhaseAttack {
		if len(msg.Pending) > 0 || len(msg.Table) > 0 { // after a defence the round ends
			return map[string]any{"type": "end_turn"}
		}
		return map[string]any{"type": "play_card", "card": msg.Hand[0]}
	}
	for attackCard, defence := range msg.Table {
		if defence != "" {
			continue
		}
		for _, card := range msg.Hand {
			if game.CanBeat(attackCard, card, trump) {
				return map[string]any{"type": "play_card", "card": card, "attack_card": attackCard}
			}
		}
	}
	return map[string]any{"type": "pickup"}
}

type stats struct {
	mu       sync.Mutex
	times    map[string][]time.Duration
	errors   map[string]int
	finished int // every finished game is seen by both players
}

func (s *stats) add(what string, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.times[what] = append(s.times[what], d)
}

func (s *stats) fail(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errors[what]++
}

func (s *stats) gameSeen() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finished++
}

func percentile(times []time.Duration, p int) time.Duration {
	if len(times) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(times))
	return sorted[(len(sorted)-1)*p/100].Round(10 * time.Microsecond)
}

func (s *stats) report(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fmt.Printf("%-10s %8s %10s %10s %10s %10s\n", "", "count", "p50", "p95", "p99", "max")
	for _, what := range []string{"register", "websocket", "move"} {
		t := s.times[what]
		fmt.Printf("%-10s %8d %10s %10s %10s %10s\n", what, len(t), percentile(t, 50), percentile(t, 95), percentile(t, 99), percentile(t, 100))
	}
	if d > 0 {
		fmt.Printf("moves per second: %.0f, games finished: %d\n", float64(len(s.times["move"]))/d.Seconds(), s.finished/2)
	}
	for what, n := range s.errors {
		fmt.Printf("ERROR x%d: %s\n", n, what)
	}
}
