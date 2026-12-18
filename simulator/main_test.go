package main

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestStepStaysInHall(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	p := point{0, 0}
	for range 100000 {
		p = step(p, 5, rng)
		if p.X < 0 || p.X > hallWidth || p.Y < 0 || p.Y > hallDepth {
			t.Fatalf("label left the hall: %+v", p)
		}
	}
}

func TestNearRoutersOnlyInRange(t *testing.T) {
	for _, r := range routers {
		got := nearRouters(r.Pos)
		found := false
		for _, n := range got {
			found = found || n.ID == r.ID
			if d := (n.Pos.X-r.Pos.X)*(n.Pos.X-r.Pos.X) + (n.Pos.Y-r.Pos.Y)*(n.Pos.Y-r.Pos.Y); d > routerRange*routerRange {
				t.Errorf("%s reported out of range of %s", n.ID, r.ID)
			}
		}
		if !found {
			t.Errorf("label at %s is not seen by it", r.ID)
		}
	}
}

func TestEveryPointInHallSeenByARouter(t *testing.T) {
	for x := 0.0; x <= hallWidth; x++ {
		for y := 0.0; y <= hallDepth; y++ {
			if len(nearRouters(point{x, y})) == 0 {
				t.Fatalf("no router sees (%v, %v)", x, y)
			}
		}
	}
}

func TestSetupCreatesEveryEntityOnce(t *testing.T) {
	var mu sync.Mutex
	posts := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v2/") {
			t.Errorf("%s %s is not under API version 2", r.Method, r.URL.Path)
		}
		if r.Method == http.MethodPost {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["id"] == nil {
				t.Errorf("POST %s without id", r.URL.Path)
			}
			mu.Lock()
			posts[r.URL.Path+"/"+body["id"].(string)]++
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	if err := setup(client{srv.URL, srv.Client()}, 3); err != nil {
		t.Fatal(err)
	}
	if want := 1 + len(routers) + 3*3 + 1; len(posts) != want {
		t.Errorf("created %d entities, want %d", len(posts), want)
	}
	for k, n := range posts {
		if n != 1 {
			t.Errorf("%s created %d times", k, n)
		}
	}
}

func TestHubAssignedEntitiesHaveStableUUIDs(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	first, again := entities(3), entities(3)
	for i, e := range first {
		id := e[1].(map[string]any)["id"].(string)
		if e[0] != "providers" && !re.MatchString(id) {
			t.Errorf("%s id %q is not a UUID", e[0], id)
		}
		if again[i][1].(map[string]any)["id"] != id {
			t.Errorf("%s id %q changes between runs", e[0], id)
		}
	}
}

func TestRunSendsEveryLabelAndProximity(t *testing.T) {
	topics := make(chan map[string]any, 16)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			var m map[string]any
			if wsjson.Read(r.Context(), c, &m) != nil {
				return
			}
			topics <- m
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go run(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), 10, 20, rand.New(rand.NewPCG(5, 6)))

	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case m := <-topics:
			topic := m["topic"].(string)
			payload := m["payload"].([]any)
			if topic == "location_updates" {
				ids := map[any]bool{}
				for _, l := range payload {
					ids[l.(map[string]any)["provider_id"]] = true
				}
				if len(ids) != 10 {
					t.Fatalf("location update has %d labels, want 10", len(ids))
				}
			}
			if topic == "proximity_updates" && len(payload) < 10 {
				t.Fatalf("proximity update has %d entries, want at least one per label", len(payload))
			}
			seen[topic] = true
		case <-ctx.Done():
			t.Fatalf("topics seen before timeout: %v", seen)
		}
	}
}
