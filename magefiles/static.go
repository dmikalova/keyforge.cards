//go:build mage

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/andybalholm/brotli"
	"github.com/magefile/mage/mg"
)

// vendorDir holds the vendored scripts and the wasm, with a precompressed
// .br next to each (see VENDOR.md there).
const vendorDir = "internal/web/static/js/vendor"

// Static is the namespace of the static file tasks.
type Static mg.Namespace

// Brotli compresses each vendored .js and .wasm file at brotli 11 into a .br
// file next to it. Commit the result: the server embeds both and serves the
// .br to a browser that accepts it. A test fails when a .br is stale.
func (Static) Brotli() error {
	for _, ext := range []string{".js", ".wasm"} {
		files, err := filepath.Glob(filepath.Join(vendorDir, "*"+ext))
		if err != nil {
			return err
		}

		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				return err
			}

			var out bytes.Buffer

			w := brotli.NewWriterLevel(&out, brotli.BestCompression)
			if _, err := w.Write(raw); err != nil {
				return err
			}

			if err := w.Close(); err != nil {
				return err
			}

			if err := os.WriteFile(f+".br", out.Bytes(), 0o644); err != nil {
				return err
			}

			fmt.Printf(
				"%s: %d -> %d bytes\n",
				strings.TrimPrefix(f, vendorDir+"/"),
				len(raw),
				out.Len(),
			)
		}
	}

	return nil
}
