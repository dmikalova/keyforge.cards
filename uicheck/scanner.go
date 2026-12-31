package main

import (
	"encoding/json"
	"strings"
	"time"

	"rsc.io/qr"
)

// scanCode is the text of the QR code of the fake camera. It looks like the
// ID of a deck.
const scanCode = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"

// qrRows draws text as rows of 0 and 1 for the fake camera.
func qrRows(text string) string {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		panic(err)
	}

	rows := make([]string, code.Size)

	for y := range rows {
		var b strings.Builder

		for x := range code.Size {
			if code.Black(x, y) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}

		rows[y] = b.String()
	}

	j, _ := json.Marshal(rows)

	return string(j)
}

// amasserScanner checks the choice of the QR reader, the camera set-up and
// the enhanced reader (barcode-detector with zxing-wasm, from /static).
func (c *checker) amasserScanner() {
	c.dropScript()

	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	defer c.eval(`localStorage.removeItem('scan-scanner')`)

	c.wait(800 * time.Millisecond)

	// Each check starts and stops the camera by the buttons, like a person.
	start := func(setup string) string {
		return c.eval(`new Promise(r => {
			localStorage.removeItem('scan-scanner');
			` + setup + `
			const note = document.getElementById('scan-camera-note');
			document.getElementById('scan-camera').click();
			const t0 = Date.now();
			const wait = () => {
				if (!document.getElementById('scan-stage').hidden || note.textContent.startsWith('The camera') || Date.now() - t0 > 8000) {
					setTimeout(() => r([note.textContent, document.getElementById('scan-focus-hint').hidden].join(' | ')), 200);
				} else setTimeout(wait, 100);
			};
			wait();
		})`)
	}
	stop := func() {
		c.eval(`document.getElementById('scan-camera-stop').click()`)
		c.wait(200 * time.Millisecond)
	}

	// Auto uses the reader of the browser when it has one. The enhanced reader stays unloaded.
	got := start(`document.getElementById('scan-scanner').value = 'auto';`)
	vendor := c.eval(
		`performance.getEntriesByType('resource').filter(e => e.name.includes('/vendor/')).length + ' ' +
		document.getElementById('scan-scanner').value + ' ' + window.amasserGumArg`,
	)
	c.expect(
		"Auto uses the built-in reader, loads nothing of the enhanced one, and asks for the back camera at 1280x720",
		got == "Scanner: built-in | true" &&
			vendor == `0 auto {"video":{"facingMode":"environment","width":{"ideal":1280},"height":{"ideal":720}}}`,
		got+" / "+vendor,
	)
	stop()

	// Focus: a camera with focus control gets the continuous mode, 1920x1080 and a hint, and a tap asks for a focus.
	got = start(
		`window.amasserApplied = []; window.amasserCaps = {focusMode: ['manual', 'single-shot', 'continuous'], width: {max: 1920}, height: {max: 1080}};`,
	)
	applied := c.eval(`window.amasserApplied.join(' ')`)
	c.expect(
		"a camera with focus control starts in continuous focus at up to 1920x1080 and shows the tap hint",
		got == "Scanner: built-in | false" &&
			strings.Contains(
				applied,
				`"ideal":1920`,
			) && strings.Contains(applied, `"focusMode":"continuous"`),
		got+" / "+applied,
	)
	c.eval(
		`document.getElementById('scan-video').dispatchEvent(new MouseEvent('click', {clientX: 50, clientY: 50, bubbles: true}))`,
	)
	c.wait(200 * time.Millisecond)
	applied = c.eval(`window.amasserApplied.join(' ')`)
	c.expect(
		"a tap on the picture asks the camera for one focus",
		strings.Contains(applied, `"focusMode":"single-shot"`),
		applied,
	)
	stop()

	// A camera that refuses the settings still starts. A camera without focus control shows no hint.
	got = start(
		`window.amasserApplied = []; window.amasserApplyThrows = true; window.amasserCaps = {focusMode: ['continuous']};`,
	)
	c.expect(
		"a camera that refuses the settings still starts",
		strings.HasPrefix(got, "Scanner: built-in"),
		got,
	)
	stop()

	got = start(
		`window.amasserApplied = []; window.amasserApplyThrows = false; window.amasserCaps = {};`,
	)
	applied = c.eval(`window.amasserApplied.length + ''`)
	c.expect("a camera without focus control gets no setting and no tap hint",
		got == "Scanner: built-in | true" && applied == "0", got+" / "+applied)
	stop()

	// A browser without the reader: Auto takes the enhanced one, from this site.
	got = start(`delete window.amasserCaps; delete window.BarcodeDetector;`)
	res := c.eval(
		`JSON.stringify(performance.getEntriesByType('resource').filter(e => e.name.includes('/vendor/')).map(e =>
		[new URL(e.name).origin === location.origin, new URL(e.name).pathname, e.encodedBodySize < e.decodedBodySize]))`,
	)
	c.expect(
		"Auto takes the enhanced reader without BarcodeDetector, and loads its script and wasm from this site, compressed",
		got == "Scanner: enhanced | true" &&
			strings.Contains(
				res,
				`[true,"/static/js/vendor/barcode-detector-3.2.6.min.js",true]`,
			) &&
			strings.Contains(res, `[true,"/static/js/vendor/zxing_reader-3.1.9.wasm",true]`),
		got+" / "+res,
	)
	stop()

	// Built-in without a reader says so.
	got = start(
		`localStorage.setItem('scan-scanner', 'builtin'); document.getElementById('scan-scanner').value = 'builtin'; document.getElementById('scan-scanner').dispatchEvent(new Event('change'));`,
	)
	c.expect("Built-in without a reader of the browser says so",
		strings.Contains(got, "no built-in QR reader"), got)

	// The choice is kept, and a change while the camera runs starts it again with the other reader.
	c.eval(
		`document.getElementById('scan-scanner').value = 'enhanced'; document.getElementById('scan-scanner').dispatchEvent(new Event('change'))`,
	)
	stored := c.eval(`localStorage.getItem('scan-scanner')`)
	c.open("/scan")
	c.wait(800 * time.Millisecond)
	got = c.eval(`document.getElementById('scan-scanner').value`)
	c.expect(
		"the scanner choice is kept in the browser",
		stored == "enhanced" && got == "enhanced",
		stored+" / "+got,
	)

	// A real read: the enhanced reader finds the QR code that the fake camera shows.
	c.eval(`window.amasserQR = ` + qrRows(scanCode))
	got = c.eval(`new Promise(r => {
		const t0 = Date.now();
		document.getElementById('scan-camera').click();
		const wait = () => {
			const seen = window.amasserTexts || [];
			if (seen.length || Date.now() - t0 > 12000) {
				r([document.getElementById('scan-camera-note').textContent, seen.join(','), seen.length].join(' | '));
			} else setTimeout(wait, 150);
		};
		wait();
	})`)
	c.expect(
		"the enhanced reader reads a QR code from the camera, once",
		got == "Scanner: enhanced | "+scanCode+" | 1",
		got,
	)
	c.shot("scan-enhanced")

	// A hidden tab stops the camera and its reads.
	got = c.eval(`new Promise(r => {
		Object.defineProperty(document, 'hidden', {configurable: true, value: true});
		document.dispatchEvent(new Event('visibilitychange'));
		const before = (window.amasserTexts || []).length;
		const state = [getComputedStyle(document.getElementById('scan-camera')).display !== 'none', window.amasserTracks.slice(-1)[0].readyState,
			document.getElementById('scan-video').srcObject === null].join(' | ');
		delete document.hidden;
		setTimeout(() => r(state + ' | ' + ((window.amasserTexts || []).length - before)), 1500);
	})`)
	c.expect(
		"a hidden tab stops the enhanced camera and its reads",
		got == "true | ended | true | 0",
		got,
	)
}
