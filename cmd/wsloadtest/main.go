// Command wsloadtest opens many real WebSocket sessions and reports connect
// latency plus message/error counts. It is a deliberately small M6.4 probe for
// backpressure and per-instance connection limits.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"felix-room-ops-core/internal/ruleset/killer3"
)

type guest struct {
	PlayerID string `json:"player_id"`
	Token    string `json:"token"`
}

type roomInfo struct {
	RoomID string `json:"room_id"`
}

func main() {
	base := flagString("base", "http://127.0.0.1:10000", "server base URL")
	rooms := flagInt("rooms", 10, "rooms to create")
	seats := flagInt("seats", 12, "seats per room (= WS connections per room)")
	duration := flagDuration("duration", 15*time.Second, "connection hold duration")
	flagParse()

	ctx, cancel := context.WithTimeout(context.Background(), *duration+60*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 10 * time.Second}
	wsBase, err := wsBaseURL(*base)
	if err != nil {
		fmt.Fprintf(os.Stderr, "wsloadtest: %v\n", err)
		os.Exit(2)
	}

	type session struct {
		roomID string
		token  string
	}
	sessions := make([]session, 0, *rooms**seats)
	for i := 0; i < *rooms; i++ {
		guests := make([]guest, *seats)
		for j := range guests {
			g, err := issueGuest(ctx, client, *base)
			if err != nil {
				fmt.Fprintf(os.Stderr, "guest: %v\n", err)
				os.Exit(1)
			}
			guests[j] = g
		}
		room, err := createRoom(ctx, client, *base, guests, *seats)
		if err != nil {
			fmt.Fprintf(os.Stderr, "create room: %v\n", err)
			os.Exit(1)
		}
		for _, g := range guests {
			sessions = append(sessions, session{roomID: room.RoomID, token: g.Token})
		}
	}
	fmt.Printf("setup: %d rooms x %d seats = %d ws sessions\n", *rooms, *seats, len(sessions))

	var connected, failed, messages atomic.Int64
	latencies := make([]time.Duration, 0, len(sessions))
	var latMu sync.Mutex
	deadline := time.Now().Add(*duration)
	var wg sync.WaitGroup
	for _, s := range sessions {
		wg.Add(1)
		go func(s session) {
			defer wg.Done()
			u := fmt.Sprintf("%s/api/v1/rooms/%s/ws?token=%s&after=0", wsBase, url.PathEscape(s.roomID), url.QueryEscape(s.token))
			start := time.Now()
			conn, _, err := websocket.DefaultDialer.DialContext(ctx, u, nil)
			if err != nil {
				failed.Add(1)
				return
			}
			connected.Add(1)
			latMu.Lock()
			latencies = append(latencies, time.Since(start))
			latMu.Unlock()
			defer conn.Close()
			_ = conn.SetReadDeadline(deadline)
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
				messages.Add(1)
			}
		}(s)
	}
	wg.Wait()
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	fmt.Printf("connected=%d failed=%d messages=%d p50=%s p95=%s\n",
		connected.Load(), failed.Load(), messages.Load(), pct(latencies, 0.50), pct(latencies, 0.95))
}

func wsBaseURL(base string) (string, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	return u.String(), nil
}

func issueGuest(ctx context.Context, c *http.Client, base string) (guest, error) {
	var g guest
	err := doJSON(ctx, c, http.MethodPost, base+"/api/v1/auth/guest", "", nil, &g)
	return g, err
}

func createRoom(ctx context.Context, c *http.Client, base string, guests []guest, seats int) (roomInfo, error) {
	players := make([]string, 0, len(guests))
	for _, g := range guests {
		players = append(players, g.PlayerID)
	}
	body := map[string]any{"rule_set": killer3.Name, "players": players}
	if seats <= 4 {
		body["settings"] = map[string]int{"killers": 1}
	}
	var room roomInfo
	err := doJSON(ctx, c, http.MethodPost, base+"/api/v1/rooms", guests[0].Token, body, &room)
	return room, err
}

func doJSON(ctx context.Context, c *http.Client, method, endpoint, token string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, rdr)
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("%s %s: %s: %s", method, endpoint, resp.Status, raw)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func pct(values []time.Duration, p float64) time.Duration {
	if len(values) == 0 {
		return 0
	}
	i := int(float64(len(values))*p) - 1
	if i < 0 {
		i = 0
	}
	return values[i]
}

// Tiny flag wrappers keep the command's imports obvious.
func flagString(name, value, usage string) *string      { return flagSet.String(name, value, usage) }
func flagInt(name string, value int, usage string) *int { return flagSet.Int(name, value, usage) }
func flagDuration(name string, value time.Duration, usage string) *time.Duration {
	return flagSet.Duration(name, value, usage)
}
func flagParse() { flagSet.Parse(os.Args[1:]) }

var flagSet = newFlagSet()

func newFlagSet() *flag.FlagSet { return flag.NewFlagSet("wsloadtest", flag.ExitOnError) }
