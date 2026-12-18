package server

import (
	"context"
	"image"
	"net/http"
	"strconv"
	"sync"
	"time"

	kfui "github.com/dmikalova/keyforge-ui"
	kfpreview "github.com/dmikalova/keyforge-ui/preview"
	"github.com/dmikalova/mklv-ui/preview"
)

// RandomOGPath is the path of the random link preview of the landing page:
// the landing preview with the cards of a seed from the card pool.
const RandomOGPath = "/og/random.webp"

const (
	// randomOGCache is the number of drawn previews that the server keeps.
	randomOGCache = 64
	// cacheRandomOG lets a chat app keep a preview: the seed picks the same
	// cards while the pool stays the same.
	cacheRandomOG = "public, max-age=86400"
	// cardTimeout bounds the load of one card image.
	cardTimeout = 10 * time.Second
)

// randomOG draws the random previews of the landing page.
type randomOG struct {
	pick func(seed int) []string
	get  kfpreview.Images

	mu    sync.Mutex
	drawn map[int][]byte
	order []int
}

func newRandomOG(pick func(int) []string) *randomOG {
	client := &http.Client{Timeout: cardTimeout}

	return &randomOG{
		pick: pick,
		get: kfpreview.CachedImages(func(ctx context.Context, u string) (image.Image, error) {
			return preview.Fetch(ctx, client, u)
		}),
		drawn: map[int][]byte{},
	}
}

// ServeHTTP serves the preview of the seed in kfui.TileSeedParam. Without
// cards, it sends the static landing preview.
func (o *randomOG) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	seed, ok := kfui.ParseTileSeed(r.URL.Query().Get(kfui.TileSeedParam))
	if !ok {
		http.NotFound(w, r)

		return
	}

	b, err := o.image(r.Context(), seed)
	if err != nil || b == nil {
		app, _ := kfui.AppByID(kfui.Landing)
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, app.OG().Image, http.StatusFound)

		return
	}

	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Header().Set("Cache-Control", cacheRandomOG)
	_, _ = w.Write(b)
}

// image returns the preview of a seed, or nil if the pool has no cards.
func (o *randomOG) image(ctx context.Context, seed int) ([]byte, error) {
	o.mu.Lock()
	b, ok := o.drawn[seed]
	o.mu.Unlock()

	if ok {
		return b, nil
	}

	urls := o.pick(seed)
	if urls == nil {
		return nil, nil
	}

	app, _ := kfui.AppByID(kfui.Landing)
	look := kfpreview.Looks[kfui.Landing]
	look.Cards = urls

	spec, err := kfpreview.Spec(ctx, app, look, o.get)
	if err != nil {
		return nil, err
	}

	img, err := preview.Render(spec, preview.OG)
	if err != nil {
		return nil, err
	}

	b, err = kfpreview.LossyWebP(img, kfui.PreviewLimit, kfpreview.MethodLive)
	if err != nil {
		return nil, err
	}

	o.put(seed, b)

	return b, nil
}

func (o *randomOG) put(seed int, b []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if _, ok := o.drawn[seed]; ok {
		return
	}

	if len(o.order) >= randomOGCache {
		delete(o.drawn, o.order[0])
		o.order = o.order[1:]
	}

	o.drawn[seed] = b
	o.order = append(o.order, seed)
}
