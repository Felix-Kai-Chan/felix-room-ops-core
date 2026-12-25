// Command loadtest is a lightweight, dependency-free room-server load probe.
//
// It creates a few rooms, then drives read-heavy traffic (view/events) plus a
// small amount of advance calls from many goroutines, reporting RPS and
// p50/p95/p99 latency. It is intentionally simple: use it for a quick M3
// baseline, then profile with the admin pprof server (PPROF_ADDR).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"felix-room-ops-core/internal/ruleset/killer3"
)

type guest struct {
	PlayerID string `json:"player_id"`
	Token    string `json:"token"`
}

type roomInfo struct {
	RoomID string `json:"room_id"`
}

type loadRoom struct {
	id      string
	tokens  []string
	players []string
}

type result struct {
	latencies []time.Duration
	statuses  map[int]int
}

func main() {
	base := flag.String("base", "http://127.0.0.1:10000", "server base URL")
	rooms := flag.Int("rooms", 3, "number of rooms to create")
	players := flag.Int("players", 12, "seats per room")
	duration := flag.Duration("duration", 10*time.Second, "load duration")
	concurrency := flag.Int("concurrency", 8, "concurrent workers")
	ruleSet := flag.String("ruleset", killer3.Name, "ruleset name")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *duration+30*time.Second)
	defer cancel()
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        256,
			MaxIdleConnsPerHost: 256,
		},
	}

	created, err := setup(ctx, client, *base, *rooms, *players, *ruleSet)
	if err != nil {
		fmt.Fprintf(os.Stderr, "setup: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("setup: %d rooms x %d seats\n", len(created), *players)

	runCtx, runCancel := context.WithTimeout(context.Background(), *duration)
	defer runCancel()
	results := make([]result, *concurrency)
	var next atomic.Uint64
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < *concurrency; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			res := result{statuses: map[int]int{}}
			for runCtx.Err() == nil {
				n := next.Add(1)
				room := created[n%uint64(len(created))]
				token := room.tokens[(n/uint64(len(created)))%uint64(len(room.tokens))]
				mode := n % 20
				var method, path string
				switch {
				case mode < 15:
					method, path = http.MethodGet, "/api/v1/rooms/"+room.id+"/view"
				case mode < 19:
					method, path = http.MethodGet, "/api/v1/rooms/"+room.id+"/events?after=0"
				default:
					method, path = http.MethodPost, "/api/v1/rooms/"+room.id+"/advance"
				}
				req, err := http.NewRequestWithContext(runCtx, method, *base+path, nil)
				if err != nil {
					continue
				}
				req.Header.Set("Authorization", "Bearer "+token)
				if method == http.MethodPost {
					req.Header.Set("Content-Type", "application/json")
				}
				began := time.Now()
				resp, err := client.Do(req)
				elapsed := time.Since(began)
				if err != nil {
					if runCtx.Err() == nil {
						res.statuses[0]++
					}
					continue
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				res.statuses[resp.StatusCode]++
				res.latencies = append(res.latencies, elapsed)
			}
			results[worker] = res
		}(i)
	}
	wg.Wait()
	elapsed := time.Since(start)

	var latencies []time.Duration
	statuses := map[int]int{}
	for _, r := range results {
		latencies = append(latencies, r.latencies...)
		for code, n := range r.statuses {
			statuses[code] += n
		}
	}
	if len(latencies) == 0 {
		fmt.Println("no requests completed")
		os.Exit(1)
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	total := len(latencies)
	errors := 0
	for code, n := range statuses {
		if code == 0 || code >= 400 {
			errors += n
		}
	}
	fmt.Printf("duration=%s workers=%d requests=%d rps=%.1f errors=%d\n",
		elapsed.Round(time.Millisecond), *concurrency, total, float64(total)/elapsed.Seconds(), errors)
	fmt.Printf("latency p50=%s p95=%s p99=%s max=%s\n",
		pct(latencies, 0.50), pct(latencies, 0.95), pct(latencies, 0.99), latencies[total-1])
	fmt.Printf("statuses=%v\n", statuses)
}

func setup(ctx context.Context, client *http.Client, base string, rooms, players int, ruleSet string) ([]loadRoom, error) {
	out := make([]loadRoom, 0, rooms)
	for i := 0; i < rooms; i++ {
		guests := make([]guest, players)
		for j := 0; j < players; j++ {
			g, err := issueGuest(ctx, client, base)
			if err != nil {
				return nil, err
			}
			guests[j] = g
		}
		ids := make([]string, players)
		tokens := make([]string, players)
		for j, g := range guests {
			ids[j] = g.PlayerID
			tokens[j] = g.Token
		}
		body := map[string]any{"rule_set": ruleSet, "players": ids}
		if ruleSet == killer3.Name {
			switch players {
			case 9:
				body["settings"] = killer3.Preset9()
			case 12:
				body["settings"] = killer3.Preset12()
			case 16:
				body["settings"] = killer3.Preset16()
			}
		}
		var info roomInfo
		if err := postJSON(ctx, client, base+"/api/v1/rooms", tokens[0], body, &info); err != nil {
			return nil, err
		}
		out = append(out, loadRoom{id: info.RoomID, tokens: tokens, players: ids})
	}
	return out, nil
}

func issueGuest(ctx context.Context, client *http.Client, base string) (guest, error) {
	var g guest
	if err := postJSON(ctx, client, base+"/api/v1/auth/guest", "", nil, &g); err != nil {
		return guest{}, err
	}
	return g, nil
}

func postJSON(ctx context.Context, client *http.Client, url, token string, body, dst any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s status=%d body=%s", url, resp.StatusCode, data)
	}
	return json.Unmarshal(data, dst)
}

func pct(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	return sorted[idx]
}
