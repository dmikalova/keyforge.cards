package server

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

// VendorPath is the URL prefix of the vendored scripts and the wasm of the
// camera scanner.
const VendorPath = "/static/js/vendor/"

// vendorFiles serves the vendored files of the camera scanner (the .js and
// the .wasm files in js/vendor). Each file has a brotli copy next to it
// (the .br file, made by `mage static:brotli`), so a browser that accepts
// brotli gets it without any work on the server. A browser that accepts only
// gzip gets a gzip copy, made once on the first request. Any other browser
// gets the file as it is. The file name carries the version, so a file never
// changes for its URL and its cache lifetime is a year.
type vendorFiles struct {
	fsys fs.FS

	mu   sync.Mutex
	gzip map[string][]byte
}

func newVendorFiles(static fs.FS) *vendorFiles {
	sub, err := fs.Sub(static, "js/vendor")
	if err != nil {
		panic(err) // The embed directive guarantees the directory.
	}

	return &vendorFiles{fsys: sub, gzip: map[string][]byte{}}
}

func (v *vendorFiles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := path.Base(r.URL.Path)

	ext := path.Ext(name)
	if ext != ".js" && ext != ".wasm" {
		http.NotFound(w, r)

		return
	}

	raw, err := fs.ReadFile(v.fsys, name)
	if err != nil {
		http.NotFound(w, r)

		return
	}

	body, enc := raw, ""

	switch acceptEncoding(r.Header.Get("Accept-Encoding")) {
	case "br":
		if br, err := fs.ReadFile(v.fsys, name+".br"); err == nil {
			body, enc = br, "br"
		}
	case "gzip":
		body, enc = v.gzipped(name, raw), "gzip"
	}

	h := w.Header()
	h.Set("Content-Type", vendorType(ext))
	h.Set("Vary", "Accept-Encoding")
	h.Set("Cache-Control", "public, max-age=31536000, immutable")

	if enc != "" {
		h.Set("Content-Encoding", enc)
	}

	h.Set("Content-Length", strconv.Itoa(len(body)))

	if r.Method == http.MethodHead {
		return
	}

	_, _ = w.Write(body)
}

// gzipped returns the gzip copy of a file, made at the best level once.
func (v *vendorFiles) gzipped(name string, raw []byte) []byte {
	v.mu.Lock()
	defer v.mu.Unlock()

	if b, ok := v.gzip[name]; ok {
		return b
	}

	var out bytes.Buffer

	w, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	_, _ = w.Write(raw)
	_ = w.Close()

	v.gzip[name] = out.Bytes()

	return v.gzip[name]
}

func vendorType(ext string) string {
	if ext == ".wasm" {
		return "application/wasm"
	}

	return mime.TypeByExtension(ext)
}

// acceptEncoding picks "br", "gzip" or "" from an Accept-Encoding header. It
// honors q=0 and "*".
func acceptEncoding(header string) string {
	var br, gz, star bool

	for part := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if q, ok := quality(params); ok && q <= 0 {
			continue
		}

		switch strings.ToLower(strings.TrimSpace(name)) {
		case "br":
			br = true
		case "gzip":
			gz = true
		case "*":
			star = true
		}
	}

	switch {
	case br || star:
		return "br"
	case gz:
		return "gzip"
	default:
		return ""
	}
}

// quality returns the q value of the parameters of an Accept-Encoding entry.
func quality(params string) (float64, bool) {
	for p := range strings.SplitSeq(params, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(p), "=")
		if ok && strings.TrimSpace(k) == "q" {
			q, err := strconv.ParseFloat(strings.TrimSpace(v), 64)

			return q, err == nil
		}
	}

	return 0, false
}
