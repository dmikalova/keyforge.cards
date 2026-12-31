# Vendored scanner files

The enhanced camera scanner of the Scan page (`static/js/camera.js`) reads
QR codes with these files. The page loads them from this site only, and only
when a person starts the camera with the enhanced scanner. Nothing here is
edited by hand.

| File | Source | Version |
| --- | --- | --- |
| `barcode-detector-3.2.6.min.js` | npm `barcode-detector`, `dist/iife/ponyfill.js` | 3.2.6 |
| `zxing_reader-3.1.9.wasm` | npm `zxing-wasm`, `dist/reader/zxing_reader.wasm` | 3.1.9 |

`barcode-detector` 3.2.6 depends on exactly `zxing-wasm` 3.1.9, which is built
from `zxing-cpp` commit `16f1d281f280700abb73ea14b16f6af197a98a09`. The
script defines the global `BarcodeDetectionAPI` (the ponyfill: it does not
replace `BarcodeDetector` of the browser). The page sets the address of the
wasm file with `prepareZXingModule({ overrides: { locateFile } })`, because
the library points at jsDelivr by default.

SHA-256 of the files as they came from npm:

```text
3e3327b858c1c3b457bb30c9c8b6c927647d34dc9f15ebbf36a749f3995b296c  barcode-detector-3.2.6.min.js
98354cd653ca45dd875673c34ab4b0e995672f3eda758d6ab79a1ed8b77811f1  zxing_reader-3.1.9.wasm
```

The wasm file also holds its own SHA-256 (`ZXING_WASM_SHA256` in the script),
and it is the one above.

## Licences

| Part | Licence | Text |
| --- | --- | --- |
| barcode-detector | MIT | `LICENSE-barcode-detector.txt` |
| zxing-wasm | MIT | `LICENSE-zxing-wasm.txt` |
| zxing-cpp (compiled into the wasm) | Apache-2.0 | `LICENSE-zxing-cpp.txt`, from the pinned commit |

## Compressed copies

Each `.js` and `.wasm` file has a `.br` file next to it: the same bytes at
brotli 11. The server (`internal/server/vendor.go`) embeds both. It sends the
`.br` file with `Content-Encoding: br` to a browser that accepts it, a gzip
copy (made once, in memory) to a browser that accepts only gzip, and the plain
file to any other. `TestVendorBrotliMatchesSource` fails when a `.br` file is
missing or does not decode to its source. Make them with:

```sh
mage static:brotli
```

Sizes of the wasm file: 958,792 bytes plain, 415,251 gzip 9, 324,323 brotli 11.
The script: 50,622 bytes plain, 14,135 brotli 11.

## Upgrade

1. Pick the versions: `npm view barcode-detector version dependencies`. The
   `zxing-wasm` version must be the one that `barcode-detector` depends on.
2. Download the two tarballs once, outside the repository, and unpack them:
   `curl -sSLO https://registry.npmjs.org/barcode-detector/-/barcode-detector-X.tgz`
   (and the same for `zxing-wasm`).
3. Copy `dist/iife/ponyfill.js` to `barcode-detector-X.min.js` and
   `dist/reader/zxing_reader.wasm` to `zxing_reader-Y.wasm`. Remove the old
   files and their `.br` files.
4. Copy the `LICENSE` files again. For zxing-cpp, take `LICENSE` from the
   commit that the script names (`ZXING_CPP_COMMIT`).
5. Change `ScannerScript` and `ScannerWasm` in `internal/web/pages.go`, and
   the table and the sums in this file.
6. Run `mage static:brotli`, then `mage ci:fix && mage ci:check && mage ui:check`.
7. Look at the privacy page: it must still say that no page loads a script
   from another company.

The file names carry the versions, so the server gives them a cache lifetime
of one year, and a new version is a new URL.

The three `LICENSE-*.txt` files are served from the same route as plain text,
and the privacy page links to them. The script file itself stays byte for byte
as it came from npm, so it has no notice of its own.
