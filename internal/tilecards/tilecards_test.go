package tilecards_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	kfui "github.com/dmikalova/keyforge-ui"

	"github.com/dmikalova/keyforge.cards/internal/tilecards"
)

// images returns n image URLs in the bucket.
func images(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "https://storage.googleapis.com/bucket/images/cards/set/" + strconv.Itoa(
			i,
		) + ".webp"
	}

	return out
}

// gallery serves the pool that body returns, and counts the reads.
func gallery(t *testing.T, body func() any) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var n atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)

		b := body()
		if b == nil {
			http.Error(w, "down", http.StatusServiceUnavailable)

			return
		}

		_ = json.NewEncoder(w).Encode(b)
	}))
	t.Cleanup(srv.Close)

	return srv, &n
}

// TestPick checks that a seed picks a fan of different images, the same
// ones each time, and that another seed picks others.
func TestPick(t *testing.T) {
	t.Parallel()

	srv, _ := gallery(t, func() any { return kfui.TileCards{Images: images(300)} })
	p := tilecards.New(srv.URL, nil, nil)

	if got := p.Pick(1); got != nil {
		t.Fatalf("an empty pool picks %v", got)
	}

	if err := p.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}

	a, b, c := p.Pick(1), p.Pick(1), p.Pick(2)
	if len(a) != kfui.TileFanCards {
		t.Fatalf("%d images, want %d", len(a), kfui.TileFanCards)
	}

	seen := map[string]bool{}
	for _, u := range a {
		if seen[u] {
			t.Errorf("image %s twice", u)
		}

		seen[u] = true
	}

	if strings.Join(a, " ") != strings.Join(b, " ") {
		t.Error("the same seed picks other images")
	}

	if strings.Join(a, " ") == strings.Join(c, " ") {
		t.Error("another seed picks the same images")
	}
}

// TestFetchKeepsTheLastPool checks that a read that fails, or a pool with
// too few images, keeps the last good pool, and that the pool keeps only
// the images in the bucket.
func TestFetchKeepsTheLastPool(t *testing.T) {
	t.Parallel()

	var body any = kfui.TileCards{Images: append(images(5), "https://example.com/x.webp")}

	srv, _ := gallery(t, func() any { return body })
	p := tilecards.New(srv.URL, nil, nil)

	if err := p.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}

	want := strings.Join(p.Pick(3), " ")
	if strings.Contains(want, "example.com") {
		t.Errorf("the pool keeps an image out of the bucket: %s", want)
	}

	for _, b := range []any{nil, kfui.TileCards{Images: images(2)}} {
		body = b
		if err := p.Fetch(context.Background()); err == nil {
			t.Errorf("pool %v: no error", b)
		}

		if got := strings.Join(p.Pick(3), " "); got != want {
			t.Errorf("pool %v: picks %s, want the last pool", b, got)
		}
	}
}

// TestRun checks that Run reads the pool at once and stops with its
// context.
func TestRun(t *testing.T) {
	t.Parallel()

	srv, n := gallery(t, func() any { return kfui.TileCards{Images: images(10)} })
	p := tilecards.New(srv.URL, nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		p.Run(ctx, tilecards.Interval)
		close(done)
	}()

	for p.Pick(0) == nil {
		select {
		case <-done:
			t.Fatal("Run stopped before the first read")
		default:
			time.Sleep(time.Millisecond)
		}
	}

	cancel()
	<-done

	if n.Load() != 1 {
		t.Errorf("%d reads, want 1", n.Load())
	}

	var nilPool *tilecards.Pool
	if nilPool.Pick(0) != nil {
		t.Error("a nil pool picks images")
	}
}

// TestURL checks that $TILE_CARDS_URL takes the place of the gallery pool.
func TestURL(t *testing.T) {
	t.Parallel()

	env := map[string]string{}
	getenv := func(k string) string { return env[k] }

	if got := tilecards.URL(getenv); got != kfui.TileCardsURL() {
		t.Errorf("no override: %s, want %s", got, kfui.TileCardsURL())
	}

	env[tilecards.URLEnv] = "http://localhost:1/tile-cards.json"
	if got := tilecards.URL(getenv); got != env[tilecards.URLEnv] {
		t.Errorf("override: %s", got)
	}
}

// TestFixture checks that the fixture pool of `mage ui:check` fills a fan.
func TestFixture(t *testing.T) {
	t.Parallel()

	body, err := os.ReadFile("testdata/tile-cards.json")
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	p := tilecards.New(srv.URL, nil, nil)
	if err := p.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := p.Pick(1); len(got) != kfui.TileFanCards {
		t.Errorf("the fixture fills %d cards of a fan, want %d", len(got), kfui.TileFanCards)
	}
}
