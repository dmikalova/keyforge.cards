// Package tilecards keeps the card pool of the Cards tile of the landing
// page. The gallery serves the pool (kfui.TileCardsPath). The pool reads it
// at start and again each hour, in the background. A page render picks the
// cards of its seed from the pool in memory, so a render never waits for
// the network.
package tilecards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	kfui "github.com/dmikalova/keyforge-ui"
)

const (
	// Interval is the time between two reads of the pool.
	Interval = time.Hour
	// fetchTimeout bounds one read of the pool.
	fetchTimeout = 10 * time.Second
	// maxBody is the largest pool that the reader reads.
	maxBody = 1 << 20
	// maxImages is the most images that the pool keeps.
	maxImages = 2000
)

// URLEnv names a pool URL that takes the place of the gallery pool, such as
// the local fixture that `mage ui:check` serves. Production does not set it.
const URLEnv = "TILE_CARDS_URL"

// URL returns the pool URL: $TILE_CARDS_URL if set, else the pool of the
// gallery (kfui.TileCardsURL).
func URL(getenv func(string) string) string {
	if u := getenv(URLEnv); u != "" {
		return u
	}

	return kfui.TileCardsURL()
}

// imagePrefix is the start of each image URL that the pool keeps: the
// public bucket. The page shows the images, so the pool drops other URLs.
const imagePrefix = "https://storage.googleapis.com/"

// errEmpty is the error of a pool without enough images for a fan.
var errEmpty = errors.New("the card pool has too few images")

// Pool is the card pool of the Cards tile. The zero value is not usable:
// make one with New. A nil *Pool is an empty pool.
type Pool struct {
	url    string
	client *http.Client
	log    *slog.Logger

	mu     sync.RWMutex
	images []string
}

// New returns an empty Pool that reads the pool at url. A nil client means
// a client with the fetch timeout. A nil log means slog.Default.
func New(url string, client *http.Client, log *slog.Logger) *Pool {
	if client == nil {
		client = &http.Client{Timeout: fetchTimeout}
	}

	if log == nil {
		log = slog.Default()
	}

	return &Pool{url: url, client: client, log: log}
}

// Run reads the pool now and then at each interval, until ctx ends. A read
// that fails keeps the last good pool.
func (p *Pool) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()

	for {
		if err := p.Fetch(ctx); err != nil {
			p.log.Warn("read the card pool", "error", err, "url", p.url)
		}

		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Fetch reads the pool once and keeps it. A pool with fewer images than a
// fan is an error, and the last good pool stays.
func (p *Pool) Fetch(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return err
	}

	res, err := p.client.Do(req)
	if err != nil {
		return err
	}

	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}

	var body kfui.TileCards
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&body); err != nil {
		return err
	}

	images := make([]string, 0, min(len(body.Images), maxImages))

	for _, u := range body.Images {
		if strings.HasPrefix(u, imagePrefix) && len(images) < maxImages {
			images = append(images, u)
		}
	}

	if len(images) < kfui.TileFanCards {
		return errEmpty
	}

	p.mu.Lock()
	p.images = images
	p.mu.Unlock()

	return nil
}

// Pick returns the images of a fan, picked by the seed: kfui.TileFanCards
// images, all different. The same seed picks the same images while the pool
// stays the same. An empty pool gives nil.
func (p *Pool) Pick(seed int) []string {
	if p == nil {
		return nil
	}

	p.mu.RLock()
	defer p.mu.RUnlock()

	n := kfui.TileFanCards
	if len(p.images) < n {
		return nil
	}

	s := uint64(seed)
	r := rand.New(rand.NewPCG(s, s^0x9e3779b97f4a7c15))
	out := make([]string, 0, n)

	for _, i := range r.Perm(len(p.images))[:n] {
		out = append(out, p.images[i])
	}

	return out
}
