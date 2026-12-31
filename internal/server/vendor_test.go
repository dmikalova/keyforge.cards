package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"

	"github.com/dmikalova/keyforge.cards/internal/web"
)

const (
	vendorWasm   = VendorPath + "zxing_reader-3.1.9.wasm"
	vendorScript = VendorPath + "barcode-detector-3.2.6.min.js"
)

// vendorDirect asks the vendor handler itself, with no middleware around it.
func vendorDirect(method, target, accept string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	if accept != "" {
		r.Header.Set("Accept-Encoding", accept)
	}

	w := httptest.NewRecorder()
	newVendorFiles(web.Static).ServeHTTP(w, r)

	return w
}

func embedded(t *testing.T, name string) []byte {
	t.Helper()

	b, err := fs.ReadFile(web.Static, "js/vendor/"+name)
	if err != nil {
		t.Fatal(err)
	}

	return b
}

func TestVendorWasmNegotiation(t *testing.T) {
	raw := embedded(t, "zxing_reader-3.1.9.wasm")
	br := embedded(t, "zxing_reader-3.1.9.wasm.br")

	tests := []struct {
		name, accept, enc string
	}{
		{"brotli and gzip", "gzip, deflate, br", "br"},
		{"gzip only", "gzip, deflate", "gzip"},
		{"nothing", "", ""},
		{"identity", "identity", ""},
		{"brotli refused", "br;q=0, gzip", "gzip"},
		{"any", "*", "br"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := vendorDirect(http.MethodGet, vendorWasm, tc.accept)
			body := res.Body.Bytes()

			if res.Code != http.StatusOK {
				t.Fatalf("status %d", res.Code)
			}

			if got := res.Header().Get("Content-Encoding"); got != tc.enc {
				t.Errorf("Content-Encoding %q, want %q", got, tc.enc)
			}

			if got := res.Header().Get("Content-Type"); got != "application/wasm" {
				t.Errorf("Content-Type %q", got)
			}

			if res.Header().Get("Vary") != "Accept-Encoding" {
				t.Errorf("Vary %q", res.Header().Get("Vary"))
			}

			if cc := res.Header().
				Get("Cache-Control"); !strings.Contains(cc, "immutable") ||
				!strings.Contains(cc, "max-age=31536000") {
				t.Errorf("Cache-Control %q", cc)
			}

			if got := res.Header().Get("Content-Length"); got != strconv.Itoa(len(body)) {
				t.Errorf("Content-Length %q, body %d bytes", got, len(body))
			}

			switch tc.enc {
			case "br":
				// The stored file, as it is: no work on the server.
				if !bytes.Equal(body, br) {
					t.Errorf("the body is not the embedded .br file (%d bytes)", len(body))
				}
			case "gzip":
				zr, err := gzip.NewReader(bytes.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}

				plain, _ := io.ReadAll(zr)
				if !bytes.Equal(plain, raw) {
					t.Errorf("the gzip body does not decode to the wasm file")
				}
			default:
				if !bytes.Equal(body, raw) {
					t.Errorf("the plain body is not the wasm file")
				}
			}

			t.Logf("%s: %d bytes sent, %d raw", tc.name, len(body), len(raw))
		})
	}
}

func TestVendorHead(t *testing.T) {
	for _, accept := range []string{"br", "gzip", ""} {
		get := vendorDirect(http.MethodGet, vendorWasm, accept)
		head := vendorDirect(http.MethodHead, vendorWasm, accept)

		if head.Code != http.StatusOK || head.Body.Len() != 0 {
			t.Errorf("HEAD %q: status %d, %d body bytes", accept, head.Code, head.Body.Len())
		}

		for _, h := range []string{"Content-Length", "Content-Encoding", "Content-Type", "Cache-Control", "Vary"} {
			if head.Header().Get(h) != get.Header().Get(h) {
				t.Errorf(
					"HEAD %q: %s is %q, GET has %q",
					accept,
					h,
					head.Header().Get(h),
					get.Header().Get(h),
				)
			}
		}
	}
}

// Through the whole handler, with the compress middleware and the rate
// limit around it, the file is still the stored one and is not encoded twice.
func TestVendorThroughHandler(t *testing.T) {
	br := embedded(t, "zxing_reader-3.1.9.wasm.br")

	for _, host := range []string{"keyforge.cards", "amasser.keyforge.cards"} {
		r := httptest.NewRequest(http.MethodGet, vendorWasm, nil)
		r.Host = host
		r.Header.Set("Accept-Encoding", "gzip, deflate, br")

		w := httptest.NewRecorder()
		New(nil).Handler().ServeHTTP(w, r)

		if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "br" ||
			w.Header().Get("Content-Type") != "application/wasm" ||
			!strings.Contains(w.Header().Get("Cache-Control"), "immutable") ||
			!strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") {
			t.Errorf("%s: %d %v", host, w.Code, w.Header())
		}

		if !bytes.Equal(w.Body.Bytes(), br) {
			t.Errorf("%s: the body is not the embedded .br file", host)
		}
	}
}

func TestVendorScriptAndLicences(t *testing.T) {
	res := vendorDirect(http.MethodGet, vendorScript, "br")
	if ct := res.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("script Content-Type %q", ct)
	}

	if !bytes.Equal(res.Body.Bytes(), embedded(t, "barcode-detector-3.2.6.min.js.br")) {
		t.Errorf("the script body is not the embedded .br file")
	}

	for _, p := range []string{"LICENSE-barcode-detector.txt", "LICENSE-zxing-wasm.txt", "LICENSE-zxing-cpp.txt"} {
		res := vendorDirect(http.MethodGet, VendorPath+p, "br")
		if res.Code != http.StatusOK {
			t.Errorf("%s: status %d, want 200", p, res.Code)
		}

		if ct := res.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
			t.Errorf("%s: Content-Type %q", p, ct)
		}

		if cc := res.Header().
			Get("Cache-Control"); strings.Contains(cc, "immutable") ||
			!strings.Contains(cc, "max-age=3600") {
			t.Errorf("%s: Cache-Control %q", p, cc)
		}

		if res.Header().Get("Content-Encoding") != "" ||
			!bytes.Equal(res.Body.Bytes(), embedded(t, p)) {
			t.Errorf("%s: not the plain file", p)
		}
	}

	for _, p := range []string{"nothing.wasm", "VENDOR.md", "zxing_reader-3.1.9.wasm.br", "LICENSE-nothing.txt"} {
		if res := vendorDirect(
			http.MethodGet,
			VendorPath+p,
			"br",
		); res.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, res.Code)
		}
	}
}

// The privacy page links to the licence texts, and each link is served.
func TestPrivacyLinksTheLicences(t *testing.T) {
	page := get(t, "keyforge.cards", "/privacy").Body.String()

	for _, p := range []string{"LICENSE-barcode-detector.txt", "LICENSE-zxing-wasm.txt", "LICENSE-zxing-cpp.txt"} {
		href := `href="` + VendorPath + p + `"`
		if !strings.Contains(page, href) {
			t.Errorf("the privacy page has no %s", href)
		}

		if w := get(t, "keyforge.cards", VendorPath+p); w.Code != http.StatusOK {
			t.Errorf("%s: status %d", p, w.Code)
		}
	}
}

// RFC 9110: a coding that the header names has its own q, and "*" is for the
// codings that it does not name.
func TestAcceptEncoding(t *testing.T) {
	tests := map[string]string{
		"":                           "",
		"identity":                   "",
		"gzip":                       "gzip",
		"br":                         "br",
		"gzip, br":                   "br",
		"br;q=0, gzip":               "gzip",
		"br;q=0, *":                  "gzip",
		"br;q=0, gzip;q=0, *":        "",
		"*":                          "br",
		"*;q=0":                      "",
		"gzip, *;q=0":                "gzip",
		"BR;q=0.5":                   "br",
		"br ; q=0.0, gzip ; q=0.8":   "gzip",
		"gzip;q=0, *":                "br",
		"deflate, br;q=0, gzip;q=0":  "",
		"br;q=0.001, gzip;q=1":       "br",
		"identity;q=0, br;q=0, gzip": "gzip",
	}

	for header, want := range tests {
		if got := acceptEncoding(header); got != want {
			t.Errorf("acceptEncoding(%q) = %q, want %q", header, got, want)
		}
	}
}

// Each vendored .js and .wasm file has a .br file that decodes to it, so
// the brotli copy is never older than the source (mage static:brotli).
func TestVendorBrotliMatchesSource(t *testing.T) {
	n := 0

	err := fs.WalkDir(web.Static, "js/vendor", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() ||
			(!strings.HasSuffix(p, ".js") && !strings.HasSuffix(p, ".wasm")) {
			return err
		}

		n++

		raw, _ := fs.ReadFile(web.Static, p)

		br, err := fs.ReadFile(web.Static, p+".br")
		if err != nil {
			t.Errorf("%s has no .br file: run mage static:brotli", p)

			return nil
		}

		got, err := io.ReadAll(brotli.NewReader(bytes.NewReader(br)))
		if err != nil || !bytes.Equal(got, raw) {
			t.Errorf("%s.br is stale: run mage static:brotli", p)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if n < 2 {
		t.Errorf("found %d vendored files, want the script and the wasm", n)
	}
}
