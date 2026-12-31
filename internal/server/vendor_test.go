package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"

	"github.com/dmikalova/keyforge.cards/internal/web"
)

const vendorWasm = VendorPath + "zxing_reader-3.1.9.wasm"

func vendorGet(t *testing.T, target, accept string) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.Host = "amasser.keyforge.cards"

	if accept != "" {
		r.Header.Set("Accept-Encoding", accept)
	}

	w := httptest.NewRecorder()
	New(nil).Handler().ServeHTTP(w, r)

	return w
}

func TestVendorWasmNegotiation(t *testing.T) {
	raw, err := fs.ReadFile(web.Static, "js/vendor/zxing_reader-3.1.9.wasm")
	if err != nil {
		t.Fatal(err)
	}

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
			res := vendorGet(t, vendorWasm, tc.accept)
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

			if cc := res.Header().Get(
				"Cache-Control",
			); !strings.Contains(cc, "immutable") ||
				!strings.Contains(cc, "max-age=31536000") {
				t.Errorf("Cache-Control %q", cc)
			}

			var plain []byte

			switch tc.enc {
			case "br":
				plain, _ = io.ReadAll(brotli.NewReader(bytes.NewReader(body)))
			case "gzip":
				zr, err := gzip.NewReader(bytes.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}

				plain, _ = io.ReadAll(zr)
			default:
				plain = body
			}

			if !bytes.Equal(plain, raw) {
				t.Errorf("the body does not decode to the wasm file (%d bytes)", len(plain))
			}

			t.Logf("%s: %d bytes sent, %d raw", tc.name, len(body), len(raw))
		})
	}
}

func TestVendorScriptTypeAndUnknown(t *testing.T) {
	res := vendorGet(t, VendorPath+"barcode-detector-3.2.6.min.js", "br")
	if ct := res.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("script Content-Type %q", ct)
	}

	for _, p := range []string{"nothing.wasm", "VENDOR.md", "LICENSE-zxing-cpp.txt", "zxing_reader-3.1.9.wasm.br"} {
		if res := vendorGet(t, VendorPath+p, "br"); res.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, res.Code)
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
