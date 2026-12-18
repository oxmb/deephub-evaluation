// Command simulator feeds a DeepHub with simulated OX-Label positions and
// proximity updates of Thread routers, through the omlox REST and WebSocket APIs.
package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

var hallID = uuidOf("hall")

const (
	hallWidth    = 50.0
	hallDepth    = 30.0
	routerRange  = 13.0
	originLon    = 7.0
	originLat    = 51.0
	metresPerDeg = 111320.0
)

type point struct{ X, Y float64 }

type router struct {
	ID  string
	Pos point
}

var routers = []router{
	{"router-1", point{10, 7.5}}, {"router-2", point{25, 7.5}}, {"router-3", point{40, 7.5}},
	{"router-4", point{10, 22.5}}, {"router-5", point{25, 22.5}}, {"router-6", point{40, 22.5}},
}

func labelID(i int) string  { return fmt.Sprintf("label-%03d", i) }
func threadID(i int) string { return labelID(i) + "-thread" }
func assetID(i int) string  { return uuidOf(fmt.Sprintf("asset-%03d", i)) }

// uuidOf returns a name-based UUID, so that each run creates the same zone,
// trackable and fence IDs and teardown finds them again.
func uuidOf(name string) string {
	h := sha1.Sum([]byte("deephub-evaluation/" + name))
	h[6] = h[6]&0x0f | 0x50
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

func wgs84(p point) []float64 {
	return []float64{
		originLon + p.X/(metresPerDeg*math.Cos(originLat*math.Pi/180)),
		originLat + p.Y/metresPerDeg,
	}
}

func geoPoint(c []float64) map[string]any { return map[string]any{"type": "Point", "coordinates": c} }

// entities returns the REST collection and body of every entity, in creation order.
func entities(labels int) [][2]any {
	var gcp [][]float64
	for _, c := range []point{{0, 0}, {hallWidth, 0}, {hallWidth, hallDepth}, {0, hallDepth}} {
		gcp = append(gcp, wgs84(c), []float64{c.X, c.Y})
	}
	out := [][2]any{{"zones", map[string]any{
		"id": hallID, "type": "uwb", "name": "Test hall",
		"position": geoPoint(wgs84(point{0, 0})), "ground_control_points": gcp,
	}}}
	for _, r := range routers {
		out = append(out, [2]any{"zones", map[string]any{
			"id": uuidOf(r.ID), "type": "ibeacon", "name": "Thread router " + r.ID,
			"position": geoPoint(wgs84(r.Pos)), "radius": routerRange,
		}})
	}
	for i := 1; i <= labels; i++ {
		out = append(out,
			[2]any{"providers", map[string]any{"id": labelID(i), "type": "uwb", "name": labelID(i)}},
			[2]any{"providers", map[string]any{"id": threadID(i), "type": "ibeacon", "name": threadID(i)}},
			[2]any{"trackables", map[string]any{
				"id": assetID(i), "type": "omlox", "name": fmt.Sprintf("asset-%03d", i),
				"location_providers": []string{labelID(i), threadID(i)},
			}})
	}
	out = append(out, [2]any{"fences", map[string]any{
		"id": uuidOf("material-call-area"), "name": "Material call area", "crs": "local", "zone_id": hallID,
		"region": map[string]any{"type": "Polygon", "coordinates": [][][]float64{{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {0, 0}}}},
	}})
	return out
}

type client struct {
	base string
	http *http.Client
}

func (c client) do(method, path string, body any) error {
	var buf io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		buf = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+"/v2/"+path, buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 && !(method == http.MethodDelete && resp.StatusCode == http.StatusNotFound) {
		return fmt.Errorf("%s /%s: %s: %s", method, path, resp.Status, strings.TrimSpace(string(msg)))
	}
	return nil
}

func teardown(c client, labels int) error {
	es := entities(labels)
	for i := len(es) - 1; i >= 0; i-- {
		id := es[i][1].(map[string]any)["id"].(string)
		if err := c.do(http.MethodDelete, es[i][0].(string)+"/"+id, nil); err != nil {
			return err
		}
	}
	return nil
}

func setup(c client, labels int) error {
	if err := teardown(c, labels); err != nil {
		return err
	}
	for _, e := range entities(labels) {
		if err := c.do(http.MethodPost, e[0].(string), e[1]); err != nil {
			return err
		}
	}
	return nil
}

// step moves p by a random walk of at most maxStep metres and keeps it in the hall.
func step(p point, maxStep float64, rng *rand.Rand) point {
	a := rng.Float64() * 2 * math.Pi
	d := rng.Float64() * maxStep
	return point{
		math.Min(hallWidth, math.Max(0, p.X+d*math.Cos(a))),
		math.Min(hallDepth, math.Max(0, p.Y+d*math.Sin(a))),
	}
}

// nearRouters returns the routers that see a label at p.
func nearRouters(p point) []router {
	var out []router
	for _, r := range routers {
		if math.Hypot(p.X-r.Pos.X, p.Y-r.Pos.Y) <= routerRange {
			out = append(out, r)
		}
	}
	return out
}

func run(ctx context.Context, wsURL string, labels int, rate float64, rng *rand.Rand) error {
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	go func() {
		for {
			var m map[string]any
			if err := wsjson.Read(ctx, conn, &m); err != nil {
				return
			}
			if m["event"] == "error" {
				log.Printf("hub error: %v", m)
			}
		}
	}()

	pos := make([]point, labels+1)
	for i := 1; i <= labels; i++ {
		pos[i] = point{rng.Float64() * hallWidth, rng.Float64() * hallDepth}
	}
	tick := time.NewTicker(time.Duration(float64(time.Second) / rate))
	defer tick.Stop()
	for n := 0; ; n++ {
		now := time.Now().UTC().Format(time.RFC3339Nano)
		var locs, prox []map[string]any
		for i := 1; i <= labels; i++ {
			pos[i] = step(pos[i], 1/rate, rng)
			locs = append(locs, map[string]any{
				"position": geoPoint([]float64{pos[i].X, pos[i].Y}), "source": hallID,
				"provider_type": "uwb", "provider_id": labelID(i), "timestamp_generated": now,
			})
			for _, r := range nearRouters(pos[i]) {
				prox = append(prox, map[string]any{
					"source": uuidOf(r.ID), "provider_type": "ibeacon", "provider_id": threadID(i), "timestamp_generated": now,
				})
			}
		}
		if err := wsjson.Write(ctx, conn, map[string]any{"event": "message", "topic": "location_updates", "payload": locs}); err != nil {
			return err
		}
		if n%int(math.Max(1, 5*rate)) == 0 && len(prox) > 0 {
			if err := wsjson.Write(ctx, conn, map[string]any{"event": "message", "topic": "proximity_updates", "payload": prox}); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

func main() {
	base := flag.String("url", "http://localhost:8081/deephub", "DeepHub base URL, without the API version")
	labels := flag.Int("labels", 100, "number of OX-Labels")
	rate := flag.Float64("rate", 1, "position updates per second and label")
	flag.Parse()
	c := client{strings.TrimRight(*base, "/"), &http.Client{Timeout: 10 * time.Second}}

	var err error
	switch flag.Arg(0) {
	case "setup":
		err = setup(c, *labels)
	case "teardown":
		err = teardown(c, *labels)
	case "run":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		err = run(ctx, strings.Replace(c.base, "http", "ws", 1)+"/v1/ws/socket", *labels, *rate, rand.New(rand.NewPCG(1, 2)))
	default:
		err = fmt.Errorf("usage: simulator [flags] setup|run|teardown")
	}
	if err != nil {
		log.Fatal(err)
	}
}
