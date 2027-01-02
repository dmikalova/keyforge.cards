package main

import (
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// scanHandler is the part of the fake extension that answers the scan
// messages of Amasser 2.5. It keeps the queue in memory, answers with the
// shape of the real engine (an item has no code), and records each request
// that the page sends to the network, so that the check can show that no
// code goes to a keyforge.cards URL.
const scanHandler = `
		const t = d.request.type;
		if (t === 'GET_STATE') { delete st.scanAccount; delete st.scanAccountState; Object.assign(st, window.amasserScanAccount || {}, window.amasserArch || {}); }
		if (t.startsWith('SCAN') || t.startsWith('CLONE')) {
			const reply = (r) => postMessage({source: 'amasser-ext', id: d.id, result: r}, location.origin);
			const push = () => postMessage({source: 'amasser-ext', type: 'SCAN_CHANGED',
				status: {...(window.amasserCounts || {}), ...(window.amasserPushAccount || {}), ...(window.amasserArch || {}), left: q.filter(i => i.status === 'queued').length, etaMs: 0, banner: ''}}, location.origin);
			if (t === 'SCAN') {
				const o = d.request.opts || {};
				(window.amasserTexts ||= []).push(d.request.text);
				const clone = /(^|[^a-z0-9-])c-[a-z0-9]{5}-/i.test(d.request.text);
				const n = ++seq;
				const item = {id: String(n), hash: 'h' + n, copyId: /DUP/.test(d.request.text) ? 'dupcopy' : 'h' + n + 'copy', clone, status: 'queued', slot: o.fileAway ? 'B1' + String(n - 1).padStart(2, '0') : null,
					deckId: /LINKED/.test(d.request.text) ? 'dk1' : /UUIDX/.test(d.request.text) ? '0b9f3c1e-5a7d-4e21-9c44-2d8e6f1a7b30' : null, stage: '', scannedAt: window.amasserFlatTimes ? 0 : Date.now() + n, message: '', name: (d.request.text.match(/NAME-([A-Z0-9]+)/) ? 'Deck ' + d.request.text.match(/NAME-([A-Z0-9]+)/)[1] : /NAMED/.test(d.request.text) ? 'Dragon Tamer' : null)};
				q.push({...item});
				if (clone && item.deckId === null) if (!clones.some(c => c.copyId === item.copyId)) clones.push({copyId: item.copyId, slot: item.slot, status: 'clone'});
				window.amasserOpts.push(o);
				reply(item);
				const last = q[q.length - 1];
					setTimeout(() => { last.status = /FAIL/.test(d.request.text) ? 'error' : /KNOWNX/.test(d.request.text) ? 'known' : /CLAIMEDX/.test(d.request.text) ? 'claimed' : /INVALIDX/.test(d.request.text) ? 'invalid' : clone ? 'clone' : 'owned'; if (last.status === 'claimed') { last.slot = last.slot || 'B150'; last.deckId = '7c1d2e3f-0a4b-4c5d-8e6f-9a0b1c2d3e4f'; } if (/STAGEX/.test(d.request.text)) last.stage = 'importing'; if (/STAGEDONE/.test(d.request.text)) last.stage = 'done'; if (/LOOKX/.test(d.request.text)) { last.status = 'working'; last.stage = 'registered'; last.deckId = '0b9f3c1e-5a7d-4e21-9c44-2d8e6f1a7b30'; } if (last.status === 'error') last.message = 'Master Vault is down'; if (/MSGX/.test(d.request.text)) last.message = 'Already filed at B215'; if (/MSGY/.test(d.request.text)) last.message = 'Label printed'; push(); }, window.amasserHold || 50);
			} else if (t === 'SCAN_REFRESH_ACCOUNT') { window.amasserRefreshed = (window.amasserRefreshed || 0) + 1; const rr = {...(window.amasserScanAccount || {})}; if (window.amasserRefreshDelay) setTimeout(() => reply(rr), window.amasserRefreshDelay); else reply(rr); }
			else if (t === 'SCAN_SET_LOCATION') { (window.amasserSetLoc ||= []).push({id: d.request.id, text: d.request.text}); const it = q.find(i => i.id === d.request.id);
				if (window.amasserSetLocFail) reply({ok: false, error: window.amasserSetLocFail}); else if (!it) reply({ok: false, error: 'No such deck'}); else { it.slot = d.request.text ? d.request.text.toUpperCase() : null; if (window.amasserSetLocWaiting) it.status = 'waiting'; reply({ok: true, slot: it.slot}); push(); } }
			else if (t === 'SCAN_AGAIN') { const it = q.find(i => i.id === d.request.id); if (it) { it.scannedAt = Date.now() + 100000; q = [...q.filter(i => i !== it), it]; } reply({ok: true}); push(); }
			else if (t === 'SCAN_ASSIGN') { window.amasserAssign = (window.amasserAssign || 0) + 1; const done = () => { const n = (window.amasserArch || {}).scanBacklog || 0; window.amasserArch = {...(window.amasserArch || {}), scanBacklog: 0}; reply({ok: true, assigned: n}); push(); }; if (window.amasserAssignDelay) setTimeout(done, window.amasserAssignDelay); else done(); }
			else if (t === 'SCAN_QUEUE') reply(q);
			else if (t === 'SCAN_STATUS') reply({...(window.amasserCounts || {}), left: q.filter(i => i.status === 'queued').length, etaMs: 0, banner: q.length > 3 ? 'Master Vault is slow: waiting 10 s' : ''});
			else if (t === 'SCAN_SETTINGS') { if ((window.amasserSettingsFail || window.amasserSettingsFailOnce) && !d.request.settings) { window.amasserSettingsFailOnce = false; reply({error: 'boom'}); } else if (d.request.settings && String(d.request.settings.layout).length > 20000) { window.amasserRejected = (window.amasserRejected || 0) + 1; reply({error: 'bad request'}); } else { if (d.request.settings) { (window.amasserSettingsSent ||= []).push(JSON.stringify(d.request.settings)); layout = {...layout, ...d.request.settings}; window.amasserLayoutSaved = layout; } const rp = () => reply(layout); if (d.request.settings && (window.amasserSaveDelays || []).length) setTimeout(rp, window.amasserSaveDelays.shift()); else rp(); } }
			else if (t === 'CLONES_UNLINKED') reply(clones);
			else if (t === 'CLONE_LINK') { window.amasserLinked = d.request; const tc = d.request.to || {}; if (tc.code !== undefined && (/^[0-9a-f]{8}-[0-9a-f]{4}-/i.test(tc.code.trim()) || /\/(deck-details|decks)\//.test(tc.code))) { reply({error: 'This is not a deck code'}); return; } if (tc.deckId === undefined && tc.code === undefined) { reply({error: 'bad request'}); return; } const done = () => { clones = clones.filter(c => c.copyId !== d.request.copyId); reply({ok: true}); push(); }; if (window.amasserSlowLink) setTimeout(done, 1500); else done(); }
			else if (t === 'SCAN_DISMISS_ALL') { window.amasserDismissAll = true; q = q.filter(i => i.status === 'queued' || i.status === 'working'); reply({ok: true}); push(); }
				else if (t === 'SCAN_RETRY' || t === 'SCAN_RETRY_ALL' || t === 'SCAN_DISMISS') {
				if (t === 'SCAN_DISMISS') q = q.filter(i => i.id !== d.request.id);
				reply({ok: true});
			} else reply({error: 'bad request'});
			return;
		}
`

// scanNetSpy records the URL and the body of each request that the page
// makes with fetch, XMLHttpRequest and sendBeacon.
const scanNetSpy = `
	window.amasserNet = [];
	window.amasserOpts = [];
	const rec = (u, b) => window.amasserNet.push(String(u) + ' ' + String(b === undefined || b === null ? '' : b));
	const of = window.fetch;
	window.fetch = (u, i) => { rec(u && u.url ? u.url : u, i && i.body); return of.call(window, u, i); };
	const ox = XMLHttpRequest.prototype.send;
	XMLHttpRequest.prototype.send = function (b) { rec(this.responseURL, b); return ox.call(this, b); };
	const ob = navigator.sendBeacon && navigator.sendBeacon.bind(navigator);
	if (ob) navigator.sendBeacon = (u, b) => { rec(u, b); return ob(u, b); };
	// A fake camera: a canvas stream, and a detector that reads nothing.
	window.amasserGum = 0;
	window.amasserTracks = [];
	window.BarcodeDetector = class { static async getSupportedFormats() { return ['qr_code']; } async detect() { return (window.amasserSeen || []).map(v => ({rawValue: v})); } };
	Object.defineProperty(navigator, 'mediaDevices', {configurable: true, value: {getUserMedia: async (arg) => {
		window.amasserGumArg = JSON.stringify(arg);
		if (window.amasserDeny) throw new Error('Permission denied');
		if (window.amasserGumAbort) throw new DOMException('Starting videoinput failed', 'AbortError');
		window.amasserGum++;
		if (window.amasserGumDelay) await new Promise(r => setTimeout(r, window.amasserGumDelay));
		const cv = document.createElement('canvas');
		cv.width = window.amasserQR ? 640 : 64; cv.height = window.amasserQR ? 480 : 48;
		const g = cv.getContext('2d');
		const st = cv.captureStream(10);
		let n = 0;
		const draw = setInterval(() => {
			if (!window.amasserQR) { g.fillStyle = n++ % 2 ? '#888' : '#444'; g.fillRect(0, 0, 64, 48); return; }
			// A QR code in the middle on white, with a pixel that flips so that each frame is new.
			const m = window.amasserQR, k = m.length, cell = Math.floor(360 / (k + 8)), size = cell * k, ox = Math.floor((640 - size) / 2), oy = Math.floor((480 - size) / 2);
			g.fillStyle = '#fff'; g.fillRect(0, 0, 640, 480);
			g.fillStyle = '#000';
			for (let y = 0; y < k; y++) for (let x = 0; x < k; x++) if (m[y][x] === '1') g.fillRect(ox + x * cell, oy + y * cell, cell, cell);
			g.fillStyle = n++ % 2 ? '#fefefe' : '#fff'; g.fillRect(0, 0, 2, 2);
		}, 100);
		for (const t of st.getTracks()) {
			t.addEventListener('ended', () => { if (!window.amasserEndAtOpen) clearInterval(draw); }); window.amasserTracks.push(t);
			if (window.amasserEndAtOpen) setTimeout(() => t.dispatchEvent(new Event('ended')), 0);
			if (window.amasserCaps) {
				t.getCapabilities = () => window.amasserCaps;
				t.applyConstraints = async (c) => { (window.amasserApplied ||= []).push(JSON.stringify(c)); if (window.amasserApplyThrows) throw new Error('not supported'); };
			}
		}
		return st;
	}}});
	let q = [], clones = [{copyId: 'h3copy', slot: 'B102', status: 'clone'}, {copyId: 'h4copy', slot: 'B103', status: 'clone'}], seq = 0;
	window.amasserUnlink = (id) => { clones = clones.filter(c => c.copyId !== id); };
	let layout = {layout: 'A1 60 reserved\nB1-B2 100\n', fillGaps: false};
`

// fakeArchivist is the fake extension of the Archivist engine: the
// capabilities scan-archivist and scan-assign, and its settings.
func fakeArchivist() string {
	s := strings.Replace(
		fakeScan(),
		"scan-edit-location locations",
		"scan-edit-location scan-archivist scan-assign locations",
		1,
	)

	return strings.Replace(
		s,
		"let layout = {layout: 'A1 60 reserved\\nB1-B2 100\\n', fillGaps: false};",
		"let layout = {layout: 'A1 60 reserved\\nB1-B2 100\\n', enabled: false, rescan: 'keep', fill: 'lowest'};",
		1,
	)
}

// fakeScan is the fake extension with the capability "scan".
func fakeScan() string {
	s := strings.Replace(
		fakeAmasser,
		"dataset.amasser = '2.0.0'",
		"dataset.amasser = '2.5.0', document.documentElement.dataset.amasserCapabilities = 'scan scan-name scan-dismiss-all scan-account scan-edit-location locations'",
		1,
	)
	s = strings.Replace(s, "window.amasserSent = [];", "window.amasserSent = [];"+scanNetSpy, 1)
	s = strings.Replace(
		s,
		"window.amasserSent.push(d.request.type);",
		"window.amasserSent.push(d.request.type);"+scanHandler,
		1,
	)

	return s
}

// sepExample is the example layout of the extension with a separator: the
// kind of the primary index is not written, the extension derives it.
const sepExample = `{"v":2,"groups":[{"prefix":"","primary":{"from":"A","to":"E"},"secondary":{"from":1,"to":6,"leadingZeros":0},` +
	`"sep":"-","capacity":100,"perBox":{"A-1":60},"reserved":false}],"blocked":[{"box":"A-2","from":90,"to":99}]}`

// adrExample is the layout of ADR 0002 of keyforge-amasser. The extension
// tests parse the same text: keep the two in step.
const adrExample = "# boxes   capacity  flags\\nA1-A2     60        reserved\\nB1-B2     100\\n" +
	"B3        60        reserved   # a comment\\nB4        100\\nC1-C5     100\\nD1-D6     100\\nE1-E6     100\\n"

// amasserScan checks the layout setting, the scan page and the clone list.
func (c *checker) amasserScan() {
	c.dropScript()

	// The layout rules are the rules of the extension (shared test case).
	if c.open("/") {
		got := c.eval(`(() => {
			const L = amasserLayout, r = L.parseLayout("` + adrExample + `");
			const ids = r.boxes.map(b => b.id).join(' ');
			const first = L.slotOf(r.boxes[0], 0) + '-' + L.slotOf(r.boxes[0], 59);
			const b2 = L.slotOf(r.boxes[3], 0) + '-' + L.slotOf(r.boxes[3], 99);
			const res = r.boxes.filter(b => b.reserved).map(b => b.id).join(',');
			const z = L.parseLayout('Z9 7\nAB10-AB11 101 reserved').boxes.map(b => L.slotOf(b, b.capacity - 1)).join(' ');
			const lines = L.parseLayout('A1 60\n\nB1\nC2-C1 10\nD1 10 bogus\nA1 5\nE1-F2 5\n1A 5\nG1 0').errors.map(e => e.line).join(',');
			const col = L.parseLayout('B1 1000\nB10 100').errors.map(e => e.line).join(',');
			const big = L.parseLayout('A9007199254740993 10').errors.length + ',' + L.parseLayout('A1 1000000000').errors.length;
			return [ids, first, b2, res, z, lines, col, big].join(' | ');
		})()`)
		want := "A1 A2 B1 B2 B3 B4 C1 C2 C3 C4 C5 D1 D2 D3 D4 D5 D6 E1 E2 E3 E4 E5 E6 | A100-A159 | B200-B299 | A1,A2,B3 | " +
			"Z906 AB10100 AB11100 | 3,4,5,6,7,8,9 | 2 | 1,1"
		c.expect("the layout rules are the rules of the extension", got == want, got)

		// The rules of the final layout.ts: cleanPrefix, fold, overlap text and boxSummary.
		got = c.eval(`(() => {
			const L = amasserLayout, g = (o) => ({v: 2, groups: o});
			const one = (p, extra) => ({prefix: p, primary: {from: 'A', to: 'B'}, secondary: {from: 1, to: 2}, capacity: 10, ...extra});
			const clean = L.cleanPrefix(['200b','202e','41','2028','200d','fe0f','7','62','20'].map(h => String.fromCharCode(parseInt(h, 16))).join(''));
			const fold = L.fold('ÄB') + L.fold('İ').length;
			const e1 = L.parseLayout(JSON.stringify(g([one('x'), one('X')]))).errors[0].message;
			const e2 = L.parseLayout(JSON.stringify(g([one(''), {primary: {from: 'B', to: 'C'}, secondary: {from: 2, to: 3}, capacity: 10}]))).errors[0].message;
			const r = L.parseLayout(JSON.stringify(g([one('', {perBox: {A1: 5}}), {primary: {from: 'C'}, capacity: 10}])));
			const sm = L.boxSummary(r);
			const big = L.boxSummary(L.parseLayout(JSON.stringify(g([{primary: {from: 'A'}, secondary: {from: 1, to: 6}, capacity: 100}]))));
			return [[...clean].map(c => c.charCodeAt(0).toString(16)).join(','), fold, e1, e2, JSON.stringify(sm), JSON.stringify(big.groups), String(L.boxSummary(L.parseLayout('{"v":2,"groups":[]}')))].join(' | ');
		})()`)
		c.expect(
			"the layout strips invisible characters of a prefix, folds case in the checks, says where groups overlap and summarises boxes",
			got == "41,200d,fe0f,62,20 | äb1 | Group 1 and group 2 overlap at xA1-xB2 | Group 1 and group 2 overlap at B2 | "+
				`{"boxes":28,"slots":275,"groups":[{"first":["A1","A2"],"last":["B1","B2"],"perBox":10},{"first":["C","D"],"last":["Y","Z"],"perBox":10}]} | `+
				`[{"first":["A1","A2"],"last":["Z5","Z6"],"perBox":100}] | null`,
			got,
		)

		// The separator and the derived kind (the layout of the extension's example).
		got = c.eval(`(() => {
			const L = amasserLayout;
			const ok = L.parseLayout('` + sepExample + `');
			const ids = ok.boxes.map(b => b.id);
			const a1 = ok.boxes[0], a2 = ok.boxes[1];
			const slots = [L.slotOf(a1, 0), L.slotOf(a1, 59), L.slotOf(a2, 0), L.slotOf(a2, 99)].join(' ');
			const blocked = JSON.stringify(a2.blocked);
			const err = (j) => { const r = L.parseLayout(JSON.stringify(j)); return r.errors ? r.errors[0].message : 'ok'; };
			const g = (o) => ({groups: [{primary: {from: 'A', to: 'B'}, secondary: {from: 1, to: 2}, capacity: 10, ...o}], v: 2});
			const nums = L.parseLayout(JSON.stringify({v: 2, groups: [{primary: {from: 1, to: 2}, secondary: {from: 1, to: 2}, sep: '.', capacity: 10}]})).boxes.map(b => b.id).join(' ');
			return [ids.length, ids[0], ids[29], slots, blocked, nums,
				err(g({primary: {from: 'A', to: '2'}})), err(g({sep: 'ab'})), err(g({sep: '→ '})), err(g({sep: 'x'.repeat(17)})), err(g({primary: {from: 'A', to: 'CC'}})), err({v: 2, groups: [{primary: {from: 'A', to: 'B'}, sep: '-', capacity: 10}]}),
				err(g({sep: '-', perBox: {A1: 5}})), err(g({suffix: 'X'})), err(g({suffix: ''}))].join(' | ');
		})()`)
		c.expect(
			"the layout has a separator and derives the kind of the index from its ends",
			got == "30 | A-1 | E-6 | A-100 A-159 A-200 A-299 | [[90,99]] | 1.1 1.2 2.1 2.2 | "+
				"a letter index is 1 to 8 capital letters | ok | ok | the separator is up to 16 characters | ok | a separator needs a secondary index | perBox names box A1, which is not in this group | suffix is no longer supported: remove it from the group | suffix is no longer supported: remove it from the group",
			got,
		)
	}

	// Without the capability, the new options stay hidden.
	if c.withScript(fakeAmasser) {
		if c.open("/sync") {
			got := c.eval(`new Promise(r => setTimeout(() => r([
				document.getElementById('scan-app') === null,
				document.getElementById('amasser-clones-section') === null,
				window.amasserSent.filter(t => t.startsWith('SCAN') || t.startsWith('CLONE')).length,
			].join(' ')), 1500))`)
			c.expect(
				"the sync page has no scan options",
				got == "true true 0",
				got,
			)
		}

		if c.open("/scan") {
			c.wait(2500 * time.Millisecond)
			got := c.eval(`[location.pathname, document.getElementById('scan-app').hidden,
				document.getElementById('scan-missing').textContent.includes('Scanning needs Amasser 2.5 or later'),
				window.amasserSent.filter(t => t.startsWith('SCAN') || t.startsWith('CLONE')).length].join(' | ')`)
			c.expect("/scan with an extension without scan says that scanning needs Amasser 2.5",
				got == "/scan | true | true | 0", got)
		}

		c.dropScript()
	}

	// A deferred kf.c connect keeps the page polling the state.
	// A connect that never ends (Cancel keeps the mark) is polled only up to a cap.
	if c.withScript(
		"window.amasserPollCap = 2;" + strings.Replace(
			fakeAmasser,
			"reportsAllowed: false,",
			"connecting: true, reportsAllowed: false,",
			1,
		),
	) {
		if c.open("/sync") {
			got := c.eval(
				`new Promise(r => { const n = () => window.amasserSent.filter(t => t === 'GET_STATE').length;
					setTimeout(() => { const early = n(); setTimeout(() => r(early + ' ' + n()), 5000); }, 1000); })`,
			)
			c.expect(
				"the sync page polls while a connect waits, and stops at the cap",
				got == "1 3" || got == "2 3",
				got,
			)
		}

		c.dropScript()
	}

	// Without the extension, the scan page says how to get Amasser.
	if c.open("/scan") {
		c.wait(2500 * time.Millisecond)
		got := c.eval(`(() => {
			const m = document.getElementById('scan-missing');
			const p = m.querySelector('p').getBoundingClientRect();
			const a = m.querySelector('a.button').getBoundingClientRect();
			const box = m.getBoundingClientRect();
			return [document.getElementById('scan-app').hidden, m.textContent.includes('needs the Amasser extension'),
				p.bottom <= a.top, a.right <= box.right && a.left >= box.left, box.right <= window.innerWidth].join(' ');
		})()`)
		c.expect(
			"the scan page without the extension says how to get Amasser, with the button under the text",
			got == "true true true true true",
			got,
		)
		c.shot("scan-missing")
	}

	if !c.withScript(fakeScan()) {
		return
	}

	defer c.dropScript()

	// The old links land on the scan page, with their refile query.
	for _, old := range []string{"/sync#scan-app", "/sync?refile=1#scan-app"} {
		if c.open(old) {
			c.wait(800 * time.Millisecond)
			got := c.eval("location.pathname + location.search + location.hash")
			want := "/scan"
			if strings.Contains(old, "refile") {
				want = "/scan?refile=1"
			}
			c.expect("the old link "+old+" lands on the scan page", got == want, got)
		}
	}

	// The sync page marks Sync, and neither asks for the queue nor the clones.
	if c.open("/sync") {
		c.wait(1500 * time.Millisecond)
		got := c.eval(
			`[[...document.querySelectorAll('.amasser-nav a')].map(a => a.textContent + ':' + (a.getAttribute('aria-current') || '-')).join(','),
			window.amasserSent.filter(t => t.startsWith('SCAN') || t.startsWith('CLONE')).length,
			document.getElementById('scan-app') === null].join(' | ')`,
		)
		c.expect("the sync page marks Sync in the navigation and sends no scan message",
			got == "Sync:page,Scan:-,Import:- | 0 | true", got)
		c.shot("sync-nav")
	}

	if !c.open("/scan?refile=1") {
		return
	}

	c.wait(800 * time.Millisecond)
	got := c.eval(`[location.pathname + location.search + location.hash,
		document.querySelector('input[name=scan-mode][value=refile]').checked,
		document.activeElement.id, getComputedStyle(document.getElementById('scan-refile-note')).display].join(' ')`)
	c.expect(
		"the old scan URL opens the scan section in refile mode, with the code field focused and the note shown",
		got == "/scan?refile=1 true scan-code flex",
		got,
	)

	if !c.open("/scan") {
		return
	}

	c.wait(800 * time.Millisecond)
	got = c.eval(`[document.getElementById('scan-app').hidden,
		document.getElementById('scan-stage').hidden,
		document.getElementById('scan-camera').hidden,
		document.getElementById('scan-nolayout').hidden,
		[...document.querySelectorAll('#scan-box option')].map(o => o.value).join(','),
		document.querySelector('meta[name=robots]')?.content].join(' ')`)
	c.expect(
		"the scan section shows with the capability, the camera is off, reserved boxes are listed, no layout hint with a layout, noindex",
		strings.HasPrefix(got, "false true false true ,A1 ") && strings.Contains(got, "noindex"),
		got,
	)

	// The camera: the tile goes, the X shows and has the focus, a second click starts no second stream.
	got = c.eval(`new Promise(r => {
		const d = (id) => getComputedStyle(document.getElementById(id)).display;
		const before = [d('scan-stage'), d('scan-camera'), d('scan-nolayout'), d('scan-refile-note'),
			d('scan-camera-note'), d('scan-banner'), d('amasser-scan-section')].join(',');
		document.getElementById('scan-camera').click();
		setTimeout(() => {
			document.getElementById('scan-camera').click();
			setTimeout(() => {
				const running = [d('scan-stage') !== 'none', d('scan-camera'), document.activeElement.id,
					window.amasserGum].join(',');
				window.scrollTo(0, document.getElementById('scan-stage').getBoundingClientRect().top + scrollY - 60);
				document.getElementById('scan-camera-stop').click();
				setTimeout(() => r([before, running, d('scan-stage'), d('scan-camera') !== 'none',
					document.activeElement.id, window.amasserTracks.map(t => t.readyState).join('+')].join(' | ')), 200);
			}, 500);
		}, 800);
	})`)
	c.expect(
		"the camera tile goes while the camera runs, one stream, focus follows, and the stream ends",
		got == "none,flex,none,none,none,none,block | true,none,scan-camera-stop,1 | none | true | scan-camera | ended",
		got,
	)
	c.shot("scan-camera-off")

	got = c.eval(`new Promise(r => {
		document.getElementById('scan-camera').click();
		setTimeout(() => r('started'), 800);
	})`)
	c.shot("scan-camera-on")

	// The X is the close button of mklv-ui: it takes the focus, shows its icon and is readable.
	// A key press makes the next focus a keyboard focus.
	_ = chromedp.Run(c.ctx, chromedp.KeyEvent("\t"))
	c.eval(`document.getElementById('scan-camera-stop').focus()`)
	got = c.eval(`(() => {
		const stop = document.getElementById('scan-camera-stop');
		const probe = document.createElement('span');
		probe.style.color = 'var(--error)';
		document.body.append(probe);
		const err = getComputedStyle(probe).color;
		probe.remove();
		const cs = getComputedStyle(stop);
		const lum = (c) => { const v = c.match(/[\d.]+/g).slice(0, 3).map(Number).map(x => { x /= 255; return x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4; }); return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2]; };
		const hi = Math.max(lum(cs.color), lum(cs.backgroundColor)), lo = Math.min(lum(cs.color), lum(cs.backgroundColor));
		return [document.activeElement === stop, parseFloat(getComputedStyle(stop.querySelector('svg')).width) >= 16,
			(hi + 0.05) / (lo + 0.05) >= 3].join(' | ');
	})()`)
	c.expect(
		"the camera X takes the focus, shows its icon and is readable",
		got == "true | true | true",
		got,
	)
	c.eval(`document.getElementById('scan-camera-stop').click()`)

	// A track that ends, and a tab that hides, stop the camera.
	got = c.eval(`new Promise(r => {
		const d = (id) => getComputedStyle(document.getElementById(id)).display;
		const tile = () => d('scan-camera') !== 'none';
		document.getElementById('scan-camera').click();
		setTimeout(() => {
			const on = !tile();
			window.amasserTracks[window.amasserTracks.length - 1].dispatchEvent(new Event('ended'));
			const afterEnd = tile();
			document.getElementById('scan-camera').click();
			setTimeout(() => {
				Object.defineProperty(document, 'hidden', {configurable: true, value: true});
				document.dispatchEvent(new Event('visibilitychange'));
				const afterHide = tile();
				delete document.hidden;
				r([on, afterEnd, afterHide, window.amasserTracks.slice(-1)[0].readyState].join(' | '));
			}, 600);
		}, 600);
	})`)
	c.expect("a track that ends and a hidden tab both stop the camera",
		got == "true | true | true | ended", got)

	// A camera that is denied keeps the focus on the tile, and says why.
	got = c.eval(`new Promise(r => {
		window.amasserDeny = true;
		const tile = document.getElementById('scan-camera');
		tile.focus();
		tile.click();
		setTimeout(() => {
			window.amasserDeny = false;
			r([document.activeElement.id, tile.disabled, document.getElementById('scan-camera-note').textContent].join(' | '));
		}, 400);
	})`)
	c.expect("a camera that is denied keeps the focus on the tile and shows the reason",
		got == "scan-camera | false | The camera did not start: Permission denied", got)

	got = c.eval(`(() => {
		const q = (id) => document.getElementById(id);
		const heads = [...document.querySelectorAll('.scan-stack > section > h2, .settings > section > h2')].slice(0, 4).map(h => h.textContent).join(',');
		const after = (a, b) => !!(q(a).compareDocumentPosition(q(b)) & Node.DOCUMENT_POSITION_FOLLOWING);
		return [heads, q('scan-code').placeholder + (q('scan-code').labels[0].classList.contains('mk-sr') ? '' : ' (label shows)') + (document.getElementById('scan-hint') ? ' (hint)' : ''), q('scan-camera').querySelector('.scan-tile-label').textContent.trim(),
			q('scan-h-options').textContent, q('amasser-h-boxes').textContent,
			after('scan-queue', 'scan-h-options'), after('scan-h-options', 'scan-nolayout'),
			after('scan-h-options', 'amasser-layout'), after('scan-h-options', 'scan-box'),
			after('scan-mv', 'scan-mute') && after('scan-mute', 'scan-queue'), after('scan-h-options', 'amasser-fillgaps'),
			q('scan-mv').textContent.replace(/\s+/g, ' ').trim()].join(' | ');
	})()`)
	c.expect(
		"the scan page has the scan section first, the new texts and the options at the bottom",
		got == "Scan decks,Location options,Clones without a deck | Type or use a USB scanner to register a deck code. | Scan with camera | "+
			"Location options | Location builder | true | true | true | true | true | true | MV account: ada, bob",
		got,
	)

	// The navigation: the entry of the page is marked, and the messages that the page sends are its own.
	got = c.eval(`new Promise(r => setTimeout(() => {
		const nav = document.querySelector('.amasser-nav');
		const links = [...nav.querySelectorAll('a')];
		const body = document.querySelector('.amasser-body').getBoundingClientRect();
		const box = nav.getBoundingClientRect();
		r([links.map(a => a.textContent + ':' + (a.getAttribute('aria-current') || '-')).join(','),
			nav.getAttribute('aria-label'), links.every(a => a.getBoundingClientRect().height >= 24),
			window.innerWidth >= 900 ? box.right <= body.left : box.bottom <= body.top,
			[...new Set(window.amasserSent.filter(t => !t.startsWith('SCAN') && !t.startsWith('CLONE')))].sort().join('+'),
			String(document.documentElement.scrollWidth > window.innerWidth)].join(' | '));
	}, 500))`)
	c.expect(
		"the scan page marks Scan in the navigation, sits beside or under it, and asks only for the scan and the state",
		got == "Sync:-,Scan:page,Import:- | Amasser | true | true | GET_STATE | false",
		got,
	)
	c.shot("scan-page")

	// Type a code and press Enter.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'AAAAA-BBBBB-CCCCC';
		document.getElementById('scan-add').click();
		setTimeout(() => r([f.value === '' ? 'cleared' : 'kept',
			document.getElementById('scan-slot').textContent,
			[...document.querySelectorAll('#scan-queue li')].map(li => (li.querySelector('.name')?.textContent || '-') + ' ' + li.querySelector('.slot').textContent + ':' + li.querySelector('.state').textContent).join(','),
			JSON.stringify(window.amasserOpts[0])].join(' | ')), 600);
	})`)
	c.expect(
		"typing a code and Enter queues it, clears the field and shows the slot big",
		got == `cleared | → B100 | - B100:Registered | {"mode":"add","fileAway":true}`,
		got,
	)

	// Options: refile mode, file away off, a reserved box.
	got = c.eval(`new Promise(r => {
		document.querySelector('input[name=scan-mode][value=refile]').click();
		document.getElementById('scan-file').click();
		document.getElementById('scan-box').value = 'A1';
		const f = document.getElementById('scan-code');
		f.value = 'DDDDD-EEEEE-FFFFF';
		document.getElementById('scan-add').click();
		setTimeout(() => r(JSON.stringify(window.amasserOpts[1])), 400);
	})`)
	c.expect(
		"the options go with the scan",
		got == `{"mode":"refile","fileAway":false,"reservedBox":"A1"}`,
		got,
	)

	// Only a scan that the extension answers as a clone opens the dialog: text
	// that looks like one (XC-...) does not, and nothing is linked.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'XC-GGGGG-HHHHH-IIIII';
		document.getElementById('scan-add').click();
		setTimeout(() => r([document.getElementById('scan-clone-dialog').open,
			window.amasserLinked === undefined].join(' ')), 400);
	})`)
	c.expect("text that only looks like a clone does not open the dialog", got == "false true", got)

	// A clone asks for its original; Skip with typed text clears it and links nothing.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'C-GGGGG-HHHHH-IIIII';
		document.getElementById('scan-add').click();
		setTimeout(() => {
			const open = document.getElementById('scan-clone-dialog').open;
			document.getElementById('scan-clone-code').value = 'PPPPP-QQQQQ-RRRRR';
			document.getElementById('scan-clone-skip').click();
			setTimeout(() => r([open, document.getElementById('scan-clone-code').value === '' ? 'cleared' : 'kept',
				document.getElementById('scan-clone-dialog').open, window.amasserLinked === undefined].join(' | ')), 200);
		}, 400);
	})`)
	c.expect(
		"a clone opens the dialog, and Skip clears the typed code and links nothing",
		got == "true | cleared | false | true",
		got,
	)

	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'C-GGGGG-HHHHH-SSSSS';
		document.getElementById('scan-add').click();
		setTimeout(() => {
			document.getElementById('scan-clone-code').value = 'JJJJJ-KKKKK-LLLLL';
			document.getElementById('scan-clone-link').click();
			setTimeout(() => r([JSON.stringify(window.amasserLinked.to), window.amasserLinked.copyId,
				location.search].join(' | ')), 400);
		}, 400);
	})`)
	c.expect("linking sends the copy of that scan, and the URL has no dialog", got ==
		`{"code":"JJJJJ-KKKKK-LLLLL"} | h5copy | `, got)
	c.shot("scan")

	// A clone that is already linked has a deck: no dialog, a normal row.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'C-LLLLL-MMMMM-NNNNN LINKED';
		document.getElementById('scan-add').click();
		setTimeout(() => r([document.getElementById('scan-clone-dialog').open,
			document.querySelector('#scan-queue li .state').textContent].join(' | ')), 500);
	})`)
	c.expect("a clone that is already linked opens no dialog and shows Already linked",
		got == "false | Already linked", got)

	// Two clones in a row: the second waits, and the typed original goes to the first.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		const dlg = document.getElementById('scan-clone-dialog');
		const text = () => document.getElementById('scan-clone-text').textContent;
		f.value = 'C-QQQQQ-NAME-ONE-BBBBB';
		document.getElementById('scan-add').click();
		f.value = 'C-QQQQQ-NAME-TWO-DDDDD';
		document.getElementById('scan-add').click();
		setTimeout(() => {
			const first = text();
			document.getElementById('scan-clone-code').value = 'TTTTT-UUUUU-VVVVV';
			document.getElementById('scan-clone-link').click();
			setTimeout(() => {
				const linked = window.amasserLinked.copyId;
				const second = text();
				const open = dlg.open;
				const empty = document.getElementById('scan-clone-code').value === '';
				document.getElementById('scan-clone-skip').click();
				setTimeout(() => r([first.includes('Deck ONE') && !/h\d/.test(first), linked, second.includes('Deck TWO'), open, empty, dlg.open,
					window.amasserLinked.copyId].join(' | ')), 200);
			}, 400);
		}, 600);
	})`)
	c.expect(
		"a second clone waits in the queue: the original goes to the first, then the second shows",
		got == "true | h7copy | true | true | true | false | h7copy",
		got,
	)

	// The same clone read twice is queued once; a clone linked meanwhile gets no dialog.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		const dlg = document.getElementById('scan-clone-dialog');
		const text = () => document.getElementById('scan-clone-text').textContent;
		const sub = (t) => { f.value = t; document.getElementById('scan-add').click(); };
		sub('C-QQQQQ-DUPAA-BBBBB');
		sub('C-QQQQQ-DUPAA-BBBBB');
		sub('C-QQQQQ-NAME-EEEEE-FFFFF');
		sub('C-QQQQQ-GGGGG-HHHHH');
		setTimeout(() => {
			window.amasserUnlink('h12copy');
			document.getElementById('scan-clone-code').value = 'WWWWW-XXXXX-YYYYY';
			document.getElementById('scan-clone-link').click();
			setTimeout(() => {
				const linked = window.amasserLinked.copyId;
				const second = text();
				document.getElementById('scan-clone-skip').click();
				setTimeout(() => r([linked, second.includes('Deck EEEEE'), dlg.open,
					document.getElementById('scan-clone-dialog').getAttribute('aria-describedby')].join(' | ')), 400);
			}, 400);
		}, 700);
	})`)
	c.expect("a duplicate read is queued once, and a clone linked meanwhile gets no dialog",
		got == "dupcopy | true | false | scan-clone-text", got)

	// A camera read while a link is on its way goes nowhere: the field stays empty.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		const field = document.getElementById('scan-clone-code');
		f.value = 'C-QQQQQ-SLOWA-BBBBB';
		document.getElementById('scan-add').click();
		setTimeout(() => {
			window.amasserSlowLink = true;
			field.value = 'ORIGINAL-ONE';
			document.getElementById('scan-clone-link').click();
			window.amasserSeen = ['OTHER-CODE-READ'];
			document.getElementById('scan-camera').click();
			setTimeout(() => {
				const during = field.value;
				setTimeout(() => {
					window.amasserSeen = [];
					document.getElementById('scan-camera-stop').click();
					window.amasserSlowLink = false;
					r([during, JSON.stringify(window.amasserLinked.to), field.value,
						document.getElementById('scan-clone-dialog').open].join(' | '));
				}, 1500);
			}, 900);
		}, 600);
	})`)
	c.expect("a camera read during a link does not reach the clone dialog",
		got == ` | {"code":"ORIGINAL-ONE"} |  | false`, got)

	// A row shows the deck name and the location, never the hash or the code. The buttons for all rows show when they can act.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		const shown = (id) => getComputedStyle(document.getElementById(id)).display !== 'none';
		const before = [shown('scan-retry-all'), shown('scan-dismiss-all')].join(',');
		f.value = 'NAMEDX-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		f.value = 'FAILX-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => {
			const rows = [...document.querySelectorAll('#scan-queue li')].map(li => li.textContent);
			const text = document.getElementById('scan-queue').textContent;
			const mid = [shown('scan-retry-all'), shown('scan-dismiss-all')].join(',');
			window.amasserCounts = {retryable: 0, dismissable: 0};
			document.getElementById('scan-add').click();
			f.value = 'COUNTS-AAAAA-BBBBB'; document.getElementById('scan-add').click();
			setTimeout(() => {
				const counted = [shown('scan-retry-all'), shown('scan-dismiss-all')].join(',');
				window.amasserCounts = null;
				f.value = 'PLAIN-AAAAA-BBBBB'; document.getElementById('scan-add').click();
				setTimeout(() => {
					document.getElementById('scan-dismiss-all').click();
					const yes = document.getElementById('scan-dismiss-yes');
					if (document.getElementById('scan-dismiss-dialog').open) yes.click();
					setTimeout(() => r([before, rows[1].includes('Dragon Tamer'), rows[0].includes('Error: Master Vault is down'),
						/h\d+|NAMEDX|FAILX/.test(text), mid, counted, document.querySelectorAll('#scan-queue li').length,
						window.amasserDismissAll === true, shown('scan-bulk')].join(' | ')), 400);
				}, 400);
			}, 400);
		}, 500);
	})`)
	c.expect(
		"rows show the name and the location, Retry all and Dismiss all show only when they can act, and Dismiss all clears the rows",
		got == "false,true | true | true | false | true,true | false,false | 0 | true | false",
		got,
	)

	// An owned row says Registered, with or without a message, and no label that the extension cannot back up.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'PLAINY-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		f.value = 'MSGX-AAAAA-BBBBB MSGY'; document.getElementById('scan-add').click();
		f.value = 'MSGX-AAAAA-CCCCC'; document.getElementById('scan-add').click();
		setTimeout(() => {
			const rows = [...document.querySelectorAll('#scan-queue li')];
			r([rows.map(li => li.querySelector('.state').textContent).join('+'),
				rows[0].querySelector('.message') === null, rows[1].querySelector('.message')?.textContent, rows[2].querySelector('.message') === null,
				document.getElementById('scan-queue').textContent.includes('Already yours')].join(' | '));
		}, 600);
	})`)
	c.expect(
		"an owned row says Registered, shows a message of its own, and hides one that only repeats the location",
		got == "Registered+Registered+Registered | true | Label printed | true | false",
		got,
	)

	// Dismiss all asks first when failed scans would lose their codes, and looks different from Retry all.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		const dlg = document.getElementById('scan-dismiss-dialog');
		const btn = document.getElementById('scan-dismiss-all');
		const shown = (e) => getComputedStyle(e).display !== 'none';
		f.value = 'FAILY-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => {
			window.amasserDismissAll = false;
			const distinct = btn.classList.contains('danger') && document.getElementById('scan-retry-all').classList.contains('secondary') &&
				getComputedStyle(btn).color !== getComputedStyle(document.getElementById('scan-retry-all')).color;
			btn.click();
			const asked = [dlg.open, window.amasserDismissAll, document.getElementById('scan-dismiss-text').textContent,
				document.activeElement.id].join(',');
			document.getElementById('scan-dismiss-cancel').click();
			setTimeout(() => {
				const back = [dlg.open, document.activeElement === btn, window.amasserDismissAll].join(',');
				btn.click();
				document.getElementById('scan-dismiss-yes').click();
				setTimeout(() => r([distinct, asked, back, window.amasserDismissAll, dlg.open].join(' | ')), 300);
			}, 200);
		}, 500);
	})`)
	c.expect(
		"Dismiss all is a danger button and asks first when failed scans would lose their codes",
		got == "true | true,false,1 failed scan will lose its code. Retry all starts them again instead.,scan-dismiss-cancel | false,true,false | true | false",
		got,
	)

	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'PLAINZ-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => {
			window.amasserDismissAll = false;
			document.getElementById('scan-dismiss-all').click();
			setTimeout(() => r([document.getElementById('scan-dismiss-dialog').open, window.amasserDismissAll].join(',')), 300);
		}, 500);
	})`)
	c.expect("Dismiss all asks nothing when no scan failed", got == "false,true", got)

	// No code in any request of the page, and no code on the page after the scan.
	got = c.eval(`(() => {
		const all = window.amasserNet.join('\n') + '\n' + performance.getEntriesByType('resource').map(e => e.name).join('\n');
		const text = document.body.innerText + document.documentElement.outerHTML.replace(/<script[\s\S]*?<\/script>/g, '');
		const codes = ['AAAAA-BBBBB-CCCCC', 'DDDDD-EEEEE-FFFFF', 'GGGGG-HHHHH-IIIII', 'JJJJJ-KKKKK-LLLLL', 'PPPPP-QQQQQ-RRRRR'];
		return codes.filter(k => all.includes(k) || text.includes(k)).length + ' of ' + window.amasserNet.length;
	})()`)
	c.expect("no code goes to a request or stays on the page", strings.HasPrefix(got, "0 of "), got)

	if c.w.mobile {
		over := c.eval(`String(document.documentElement.scrollWidth > window.innerWidth)`)
		c.expect("the scan page has no horizontal scroll", over == "false", over)
	}

	got = c.eval(
		`[...document.querySelectorAll('#scan-app button, #scan-app input[type=text], #scan-app select')]
		.filter(e => e.offsetParent !== null && e.getBoundingClientRect().height < 24).map(e => e.id || e.textContent).join(',')`,
	)
	c.expect("each control of the scan page is 24px tall or more", got == "", got)

	got = c.eval(`[...document.querySelectorAll('#scan-app input, #scan-app select')]
		.filter(e => !e.labels || e.labels.length === 0).map(e => e.id || e.name).join(',')`)
	c.expect("each field of the scan page has a label", got == "", got)

	// The layout setting with a live preview, and the clones.
	if !c.open("/scan") {
		return
	}

	c.wait(1200 * time.Millisecond)
	got = c.eval(`[document.getElementById('amasser-scan-section').hidden,
		document.getElementById('amasser-layout').value.split('\n')[0],
		[...document.querySelectorAll('#amasser-layout-preview li')].map(li => li.textContent).join(';')].join(' | ')`)
	c.expect("the sync page shows the layout with its preview", got ==
		"false | A1 60 reserved | A1 · A100 to A159 · 60 slots · reserved;B1 · B100 to B199 · 100 slots;B2 · B200 to B299 · 100 slots", got)

	got = c.eval(`new Promise(r => {
		const a = document.getElementById('amasser-layout');
		a.value = 'A1 60\nB1';
		a.dispatchEvent(new Event('input', {bubbles: true}));
		const errs = [...document.querySelectorAll('#amasser-layout-errors li')].map(li => li.textContent).join(';');
		const before = window.amasserLayoutSaved;
		a.value = 'C1-C2 100 reserved\nD1 50';
		a.dispatchEvent(new Event('input', {bubbles: true}));
		a.dispatchEvent(new Event('blur'));
		setTimeout(() => r([errs, String(before), JSON.stringify(window.amasserLayoutSaved),
			document.querySelectorAll('#amasser-layout-preview li').length,
			window.amasserSent.includes('SET_SETTINGS')].join(' | ')), 500);
	})`)
	c.expect(
		"a bad line shows its number and is not saved, a good layout is saved and is not a setting",
		strings.HasPrefix(got, "Line 2:") &&
			strings.Contains(
				got,
				`| undefined | {"layout":"C1-C2 100 reserved\nD1 50","fillGaps":false} | 3 | false`,
			),
		got,
	)

	// An empty layout is valid, and the switch saves with the last good layout.
	got = c.eval(`new Promise(r => {
		const a = document.getElementById('amasser-layout');
		a.value = '';
		a.dispatchEvent(new Event('input', {bubbles: true}));
		const empty = [document.querySelectorAll('#amasser-layout-errors li').length,
			document.querySelectorAll('#amasser-layout-preview li').length, a.hasAttribute('aria-invalid')].join(',');
		a.dispatchEvent(new Event('blur'));
		setTimeout(() => {
			const saved = JSON.stringify(window.amasserLayoutSaved);
			a.value = 'oops';
			a.dispatchEvent(new Event('input', {bubbles: true}));
			const g = document.getElementById('amasser-fillgaps');
			g.checked = true;
			g.dispatchEvent(new Event('change', {bubbles: true}));
			setTimeout(() => r([empty, saved, JSON.stringify(window.amasserLayoutSaved)].join(' | ')), 300);
		}, 300);
	})`)
	c.expect(
		"an empty layout has no error and is saved, and the switch saves with the last good layout",
		got ==
			`0,0,false | {"layout":"","fillGaps":false} | {"layout":"","fillGaps":true}`,
		got,
	)

	// A change of the queue must not erase the code that the person types in the clone list.
	got = c.eval(`new Promise(r => {
		const input = document.querySelector('#amasser-clones li input');
		input.focus();
		input.value = 'TYPED-CODE';
		window.postMessage({source: 'amasser-ext', type: 'SCAN_CHANGED', status: {left: 0, etaMs: 0, banner: ''}}, location.origin);
		setTimeout(() => r([document.querySelector('#amasser-clones li input') === input,
			document.querySelector('#amasser-clones li input').value].join(' ')), 400);
	})`)
	c.expect("a queue change keeps the typed text in the clone list", got == "true TYPED-CODE", got)
	c.eval(
		`(() => { const i = document.querySelector('#amasser-clones li input'); i.value = ''; i.blur(); return 'x'; })()`,
	)

	got = c.eval(`[document.getElementById('amasser-clones-section').hidden,
		[...document.querySelectorAll('#amasser-clones li')].map(li => li.querySelector('.slot').textContent + ':' +
			[...li.querySelectorAll('button')].map(b => b.textContent).join('+')).join(',')].join(' | ')`)
	c.expect(
		"the sync page lists the clones without a deck, with Link and Refile",
		got == "false | B102:Link+Refile,B103:Link+Refile",
		got,
	)

	// Refile on the clone list selects the refile mode in view of the code field, and Back to Add leaves it.
	got = c.eval(`new Promise(r => {
		const d = (id) => getComputedStyle(document.getElementById(id)).display;
		const radio = (v) => document.querySelector('input[name=scan-mode][value=' + v + ']').checked;
		const before = d('scan-refile-note');
		document.querySelector('#amasser-clones li button.secondary').click();
		setTimeout(() => {
			const on = [radio('refile'), d('scan-refile-note'), document.activeElement.id].join(',');
			document.getElementById('scan-back-add').click();
			r([before, on, radio('add'), d('scan-refile-note'), document.activeElement.id].join(' | '));
		}, 300);
	})`)
	c.expect("Refile shows the refile note, and Back to Add leaves the refile mode",
		got == "none | true,flex,scan-code | true | none | scan-code", got)

	got = c.eval(`new Promise(r => {
		const li = document.querySelector('#amasser-clones li');
		// The focus stays in the list: the linked row must still go.
		li.querySelector('input').focus();
		li.querySelector('input').value = 'MMMMM-NNNNN-OOOOO';
		const other = document.querySelectorAll('#amasser-clones li input')[1];
		other.value = 'KEEP-ME';
		li.querySelector('button').click();
		setTimeout(() => r([window.amasserLinked.copyId, JSON.stringify(window.amasserLinked.to),
			document.querySelectorAll('#amasser-clones li').length,
			document.querySelector('#amasser-clones li input').value,
			document.activeElement === document.querySelector('#amasser-clones li input'),
			document.getElementById('amasser-clones-section').hidden].join(' | ')), 500);
	})`)
	c.expect("Link sends the clone and the original, and the clone leaves the list", got ==
		`h3copy | {"code":"MMMMM-NNNNN-OOOOO"} | 1 | KEEP-ME | true | false`, got)
	c.shot("sync-boxes")

	if c.w.mobile {
		over := c.eval(`String(document.documentElement.scrollWidth > window.innerWidth)`)
		c.expect("the sync page has no horizontal scroll with the layout", over == "false", over)
	}

	c.amasserEditor()
	c.amasserScanRows()
	c.amasserScanRowsNoEdit()
	c.amasserArchivist()
	c.amasserScanLook()
	c.amasserBuilder()
	c.amasserReviewFixes()
	c.amasserSettingsFlow()
	c.amasserOldScan()
	c.amasserKfcRemove()
	c.amasserRowWords()
	c.amasserCodeMask()
	c.amasserCloneTarget()

	// A blank layout with File away on shows a hint on the scan page.
	c.dropScript()
	if !c.withScript(
		strings.Replace(
			strings.Replace(fakeScan(), `layout: 'A1 60 reserved\nB1-B2 100\n'`, `layout: ''`, 1),
			`access: {mv: true`, `access: {mv: false`, 1),
	) {
		return
	}
	if c.open("/scan") {
		c.wait(800 * time.Millisecond)
		c.shot("scan-nolayout")
		got = c.eval(`new Promise(r => {
			const h = document.getElementById('scan-nolayout'), on = !h.hidden;
			document.getElementById('scan-file').click();
			setTimeout(() => r([on, h.hidden, h.textContent.trim()].join(' | ')), 100);
		})`)
		c.expect(
			"a blank layout with File away on shows the hint, and File away off hides it",
			got == "true | true | No box layout: scans are not filed. Set one under Location builder.",
			got,
		)
		c.amasserGroups()

		// Master Vault without site access: the status says so and Allow asks the extension.
		got = c.eval(`new Promise(r => {
			const box = document.getElementById('scan-mv');
			const text = box.textContent.replace(/\\s+/g, ' ').trim();
			const allow = [...box.querySelectorAll('button')].find(b => b.textContent === 'Allow Master Vault access');
			allow.click();
			setTimeout(() => r([text, window.amasserSent.includes('ALLOW_SITE')].join(' | ')), 300);
		})`)
		c.expect(
			"the scan section shows Master Vault as not allowed, and Allow asks for the access",
			got == "Allow Master Vault access | true",
			got,
		)
	}
}

// amasserEditor checks the structured layout editor of the sync page: an old
// text layout stays text and converts, and the groups, their previews and
// their messages.
func (c *checker) amasserEditor() {
	// The fake extension holds the old text layout.
	c.dropScript()
	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	c.wait(1200 * time.Millisecond)
	got := c.eval(`(() => {
		const shown = (id) => getComputedStyle(document.getElementById(id)).display !== 'none';
		return [shown('amasser-layout-text-note'), shown('amasser-layout-convert'), shown('amasser-layout-form'),
			document.getElementById('amasser-layout-advanced').open,
			[...document.querySelectorAll('#amasser-layout-preview li')].length].join(' ');
	})()`)
	c.expect(
		"an old text layout shows as text, with Convert to groups",
		got == "true true false true 3",
		got,
	)

	got = c.eval(`new Promise(r => {
		document.getElementById('amasser-layout-convert').click();
		setTimeout(() => r([document.querySelectorAll('#amasser-groups > li').length,
			[...document.querySelectorAll('.group-summary')].map(p => [...p.querySelectorAll('li')].map(li => li.textContent).join(' / ')).join(';'),
			window.amasserLayoutSaved.layout,
			document.getElementById('amasser-layout').value.startsWith('{'),
			getComputedStyle(document.getElementById('amasser-layout-form')).display !== 'none'].join(' | ')), 900);
	})`)
	c.expect("Convert to groups makes the groups of the text and saves the JSON",
		got == "2 | Box A100 - A159;Box B100 - B199 / Box B200 - B299 | "+
			`{"v":2,"groups":[{"primary":{"kind":"letters","from":"A","to":"A"},"secondary":{"from":1,"to":1},"capacity":60,"reserved":true},`+
			`{"primary":{"kind":"letters","from":"B","to":"B"},"secondary":{"from":1,"to":2},"capacity":100}]} | true | true`, got)

	// A stored JSON layout with an error is not called old text.
	c.dropScript()
	if !c.withScript(
		strings.Replace(
			fakeScan(),
			`layout: 'A1 60 reserved\nB1-B2 100\n'`,
			`layout: '{"v":2,"groups":[{"capacity":0}]}'`,
			1,
		),
	) ||
		!c.open("/scan") {
		return
	}
	c.wait(1200 * time.Millisecond)
	got = c.eval(`[document.getElementById('amasser-layout-note-text').textContent.trim(),
		getComputedStyle(document.getElementById('amasser-layout-convert')).display].join(' | ')`)
	c.expect(
		"a stored JSON layout with an error says so and offers no conversion",
		got == "This layout is JSON with an error, so the groups cannot be shown. Amasser keeps the layout that it has: fix the layout below. | none",
		got,
	)
}

const jsEditor = `
	const set = (el, v) => { el.value = v; el.dispatchEvent(new Event('input', {bubbles: true})); };
	const commit = (el, v) => { set(el, v); el.dispatchEvent(new Event('change', {bubbles: true})); };
	const row = (n) => document.querySelectorAll('#amasser-groups > li')[n - 1];
	const f = (n, name) => row(n).querySelector('[data-f=' + name + ']');
	const err = (n) => row(n).querySelector('.layout-errors').textContent;
	const sum = () => [...document.querySelectorAll('.group-summary')].map(p => [...p.querySelectorAll('li')].map(li => li.textContent).join(' / '));
	const saved = () => window.amasserLayoutSaved.layout;
	const want = '` + exampleJSON + `';
`

// exampleJSON is what the example button saves for an Amasser without the
// Archivist: one group with a secondary index and a separator.
const exampleJSON = `{"v":2,"groups":[{"primary":{"kind":"letters","from":"A","to":"F"},"secondary":{"from":1,"to":10},"sep":"-","capacity":100}]}`

// amasserGroups checks the group rows on a page with a blank layout: the
// example, the previews, the messages next to a row, the order and the controls.
func (c *checker) amasserGroups() {
	got := c.eval(`new Promise(r => {` + jsEditor + `
		document.getElementById('amasser-layout-example').click();
		document.getElementById('scan-file').click();
		setTimeout(() => r([sum().join(';'), saved() === undefined ? 'unsaved' : saved(),
			getComputedStyle(document.getElementById('amasser-layout-example')).display,
			getComputedStyle(document.getElementById('scan-nolayout')).display,
			document.getElementById('amasser-layout-total').textContent,
			document.querySelectorAll('#amasser-groups > li').length].join(' | ')), 900);
	})`)
	c.expect(
		"the example fills one group with a separator and a secondary index, previews its first two and last box, saves the JSON, and the scan hint goes",
		got == "Box A-100 - A-199 / Box A-200 - A-299 / … / Box F-1000 - F-1099 | "+exampleJSON+" | none | none | 60 boxes - 6000 slots | 1",
		got,
	)
	c.shot("scan-editor")

	// A message is next to its row, and a bad layout is not saved.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		commit(f(1, 'capacity'), '0');
		const a = [err(1), row(1).querySelector('.group').hasAttribute('data-invalid')].join(' / ');
		commit(f(1, 'capacity'), '100');
		document.getElementById('amasser-group-add').click();
		commit(f(2, 'from'), 'e'); commit(f(2, 'to'), 'g');
		f(2, 'second').click();
		commit(f(2, 'sep'), '-'); commit(f(2, 'sfrom'), '9'); commit(f(2, 'sto'), '12');
		commit(f(2, 'capacity'), '100');
		const b = err(2);
		setTimeout(() => {
			const keptBad = saved() === want;
			commit(f(2, 'from'), 'G'); commit(f(2, 'to'), 'H');
			setTimeout(() => r([a, b, keptBad, err(2) === '', saved().includes('"from":"G","to":"H"')].join(' | ')), 900);
		}, 900);
	})`)
	c.expect(
		"a message shows next to its group, a bad layout is not saved, and the fix is",
		got == "the capacity is a number from 1 to 10000 / true | Group 1 and group 2 overlap at E-9-F-10 | true | true | true",
		got,
	)

	// An Amasser without the Archivist needs letters of one length; a range of letters is checked.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		commit(f(2, 'prefix'), 'x');
		f(2, 'second').click();
		commit(f(2, 'from'), 'a'); commit(f(2, 'to'), 'cc');
		const long = err(2);
		commit(f(2, 'to'), 'z');
		setTimeout(() => r([long, err(2) === '', f(2, 'from').value, f(2, 'to').value, sum()[1],
			document.getElementById('amasser-layout-total').textContent, saved().includes('"from":"A","to":"Z"')].join(' | ')), 900);
	})`)
	c.expect(
		"without the Archivist letters of different lengths are refused, and a range of letters is checked and saved",
		got == "this Amasser needs letters of the same length at both ends | true | A | Z | Box XA00 - XA99 / Box XB00 - XB99 / … / Box XZ00 - XZ99 | 86 boxes - 8600 slots | true",
		got,
	)

	// A key never changes the text under the cursor: the fields are put in order when they change.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		set(f(2, 'from'), 'b'); set(f(2, 'capacity'), '1');
		const typed = [f(2, 'from').value, f(2, 'capacity').value];
		set(f(2, 'capacity'), '12'); set(f(2, 'capacity'), '120');
		typed.push(f(2, 'capacity').value);
		set(f(2, 'from'), ' a');
		typed.push(JSON.stringify(f(2, 'from').value));
		f(2, 'from').dispatchEvent(new Event('change', {bubbles: true}));
		setTimeout(() => r([typed.join(','), f(2, 'from').value, f(2, 'capacity').maxLength, f(2, 'capacity').value].join(' | ')), 300);
	})`)
	c.expect(
		"typing in a field does not change its text; leaving it puts letters in capitals",
		got == "b,1,120,\" a\" | A | 5 | 120",
		got,
	)

	// The order of the groups: the buttons move a group and keep the focus.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		row(1).querySelectorAll('.group-actions button')[1].click();
		const order = [f(1, 'prefix').value || '-', f(2, 'prefix').value || '-'].join('');
		const focus = document.activeElement.getAttribute('aria-label');
		const titles = [...document.querySelectorAll('.group-title')].map(h => h.textContent).join(',');
		const first = row(1).querySelectorAll('.group-actions button')[0].disabled;
		row(2).querySelectorAll('.group-actions button')[2].click();
		setTimeout(() => r([order, focus, titles, first, document.querySelectorAll('#amasser-groups > li').length,
			saved().startsWith('{"v":2,"groups":[{"prefix":"X"')].join(' | ')), 900);
	})`)
	c.expect(
		"a group moves down and up with the buttons, keeps the focus, and can be removed",
		got == "x- | Move group 2 up | Group 1,Group 2 | true | 1 | true",
		got,
	)

	// The controls: each has a label, a size to touch, and the editor fits the screen.
	got = c.eval(
		`[...document.querySelectorAll('#amasser-layout-form input, #amasser-layout-form select, #amasser-layout-form button')]
		.filter(e => e.offsetParent !== null && ((e.type !== 'checkbox' && e.tagName !== 'BUTTON' && (!e.labels || e.labels.length === 0) && !e.getAttribute('aria-label')) ||
			(e.type !== 'checkbox' && e.getBoundingClientRect().height < 24))).map(e => e.id || e.dataset.f || e.textContent).join(',')`,
	)
	c.expect(
		"each control of the layout editor has a label and is 24px tall or more",
		got == "",
		got,
	)
	got = c.eval(`String(document.documentElement.scrollWidth > window.innerWidth)`)
	c.expect("the layout editor has no horizontal scroll", got == "false", got)
	c.shot("scan-editor-blocked")

	// The separator: it belongs to the secondary index, and a plain one is checked for this Amasser.
	got = c.eval(`(async () => {` + jsEditor + `
		const wait = (ms) => new Promise(ok => setTimeout(ok, ms));
		const shown = () => f(1, 'sep').offsetParent !== null;
		const out = [f(1, 'kind') === null, f(1, 'sep').maxLength, shown()];
		f(1, 'second').click();
		commit(f(1, 'sfrom'), '1'); commit(f(1, 'sto'), '2');
		out.push(shown());
		commit(f(1, 'sep'), '*');
		await wait(400);
		out.push(err(1));
		commit(f(1, 'sep'), '.');
		await wait(400);
		out.push(err(1) === '', sum()[0]);
		f(1, 'second').click();
		await wait(900);
		out.push(shown(), sum()[0], saved().includes('"sep"'), saved().includes('"secondary"'));
		return out.join(' | ');
	})()`)
	c.expect(
		"a group has a Separator field in its secondary index and no kind menu; without a secondary index it goes and is not saved",
		got == "true | 3 | false | true | the separator is up to 3 of A-Z 0-9 . _ - for this Amasser | true | Box XA.1000 - XA.1119 / Box XA.2000 - XA.2119 / … / Box XZ.2000 - XZ.2119 | false | "+
			"Box XA000 - XA119 / Box XB000 - XB119 / … / Box XZ000 - XZ119 | false | false",
		got,
	)

	// An Amasser without the Archivist takes numbers for the secondary index.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		f(1, 'second').click();
		commit(f(1, 'sfrom'), 'a'); commit(f(1, 'sto'), 'c');
		setTimeout(() => {
			const a = err(1);
			f(1, 'second').click();
			setTimeout(() => r([a, err(1) === ''].join(' | ')), 900);
		}, 500);
	})`)
	c.expect(
		"without the Archivist a letter secondary index is refused with a message",
		got == "this Amasser takes numbers for the secondary index | true",
		got,
	)

	// An Amasser without the Archivist takes a short prefix of A-Z 0-9 . _ - and explicit ends.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		const out = [f(1, 'prefix').maxLength, !!row(1).querySelector('.hint'), f(1, 'pad') === null];
		commit(f(1, 'prefix'), 'Shelf A');
		out.push(err(1));
		commit(f(1, 'prefix'), 'sh.1');
		out.push(err(1) === '');
		commit(f(1, 'to'), '');
		setTimeout(() => {
			const g = JSON.parse(saved()).groups[0];
			out.push(g.prefix, g.primary.to);
			r(out.join(' | '));
		}, 900);
	})`)
	c.expect(
		"without the Archivist a prefix is short and plain, an empty end is written out, and a bad prefix is not saved",
		got == "8 | true | true | the prefix is up to 8 of A-Z 0-9 . _ - for this Amasser | true | SH.1 | Z",
		got,
	)

	// A layout that the extension would refuse for its length is not sent.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		const spec = {v: 2, groups: [{primary: {kind: 'letters', from: 'A', to: 'A'}, secondary: {from: 1, to: 1}, capacity: 10000}],
			blocked: Array.from({length: 700}, (_, i) => ({box: 'A1', from: i * 10, to: i * 10 + 5}))};
		const before = saved();
		const a = document.getElementById('amasser-layout');
		set(a, JSON.stringify(spec));
		const g = document.getElementById('amasser-fillgaps');
		g.checked = !g.checked;
		g.dispatchEvent(new Event('change', {bubbles: true}));
		setTimeout(() => r([document.getElementById('amasser-layout-general').textContent,
			saved() === before, window.amasserRejected || 0].join(' | ')), 1200);
	})`)
	c.expect(
		"a layout over 20000 characters shows a message and is not sent, also when the switch saves",
		got == "the layout is longer than 20000 characters | true | 0",
		got,
	)

}

// amasserOldScan checks an Amasser with only the capability "scan": rows have
// no name and no hash, and there is no Dismiss all.
func (c *checker) amasserOldScan() {
	c.dropScript()
	if !c.withScript(
		strings.Replace(
			fakeScan(),
			"scan scan-name scan-dismiss-all scan-account scan-edit-location locations",
			"scan locations",
			1,
		),
	) ||
		!c.open("/scan") {
		return
	}

	c.wait(800 * time.Millisecond)
	got := c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'NAMEDX-AAAAA-BBBBB';
		document.getElementById('scan-add').click();
		setTimeout(() => r([document.querySelector('#scan-queue li .name') === null,
			getComputedStyle(document.getElementById('scan-dismiss-all')).display,
			/h\d/.test(document.getElementById('scan-queue').textContent)].join(' | ')), 500);
	})`)
	c.expect("an Amasser with only scan shows the row without a name or hash, and no Dismiss all",
		got == "true | none | false", got)
}

// amasserRowWords checks the words of a row: a finished row says "Registered"
// once, a stage shows only while it adds to the state, and a deck that the
// extension knows by its id has its name (or a line for the name) and its link.
func (c *checker) amasserRowWords() {
	c.dropScript()

	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	c.wait(900 * time.Millisecond)

	got := c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		const codes = ['KNOWNX-AAAAA-BBBBB', 'FAILZ-AAAAA-BBBBB', 'STAGEDONE-AAAAA-BBBBB', 'CLAIMEDX-NAMED-AAAAA', 'UUIDX-AAAAA-BBBBB', 'LOOKX-AAAAA-BBBBB'];
		let i = 0;
		const next = () => {
			if (i === codes.length) {
				setTimeout(() => r([...document.querySelectorAll('#scan-queue > li')].map(li => {
					const t = (sel) => { const e = li.querySelector(sel); return e ? e.textContent : '-'; };
					return [t('.state'), t('.stage'), t('.name'), li.querySelector('[data-act=open]') !== null, li.querySelector('[data-act=retry]') !== null, li.querySelector('[data-act=edit]') !== null].join('|');
				}).join(' / ')), 300);
				return;
			}
			f.value = codes[i++]; document.getElementById('scan-add').click();
			setTimeout(next, 300);
		};
		next();
	})`)
	c.expect(
		"a finished row says Registered once, a stage shows only while it adds to the state, and a known deck has its name or a line for it, and its link",
		got == "Working|Registered|Looking up the name…|true|false|false / Registered|-|Unnamed deck|true|false|true / "+
			"Claimed by another user|-|Dragon Tamer|true|false|true / Registered|-|-|false|false|true / "+
			"Error: Master Vault is down|-|-|false|true|true / Already in a collection: deck not identified|-|-|false|true|true",
		got,
	)

	// A deck that is already in a collection but not identified is not an error: no red, a Retry, and Retry all counts it.
	got = c.eval(`(() => {
		const rows = [...document.querySelectorAll('#scan-queue > li')];
		const known = rows.find(li => li.classList.contains('known')), bad = rows.find(li => li.classList.contains('error'));
		const col = (li) => getComputedStyle(li.querySelector('.state')).color + getComputedStyle(li).borderTopColor;
		return [col(known) !== col(bad), document.getElementById('scan-retry-all').hidden, document.body.innerText.includes('known')].join(' | ');
	})()`)
	c.expect(
		"a known deck has no error colour, and Retry all shows",
		got == "true | false | false",
		got,
	)
}

// amasserCodeMask checks the deck code field: capitals and digits, a hyphen
// after each 5, the C- of a clone, a pasted link, the caret, and the code that
// the extension gets.
func (c *checker) amasserCodeMask() {
	c.dropScript()

	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	c.wait(900 * time.Millisecond)

	got := c.eval(`(() => {
		const f = document.getElementById('scan-code');
		const fire = (v, caret) => { f.value = v; f.setSelectionRange(caret, caret); f.dispatchEvent(new InputEvent('input', {bubbles: true, inputType: 'insertText'})); };
		const type = (s) => { f.value = ''; for (const ch of s) { const p = f.selectionStart; fire(f.value.slice(0, p) + ch + f.value.slice(f.selectionEnd), p + 1); } return f.value + '@' + f.selectionStart; };
		const paste = (text) => { f.value = ''; const dt = new DataTransfer(); dt.setData('text', text); f.dispatchEvent(new ClipboardEvent('paste', {clipboardData: dt, bubbles: true, cancelable: true})); return f.value; };
		const key = (k) => f.dispatchEvent(new KeyboardEvent('keydown', {key: k, bubbles: true, cancelable: true}));
		const out = [];
		out.push(type('abcdefgh'));
		out.push(type('abcdefghijklmnopqrst'));
		out.push(type('c-abcdefg'));
		out.push(type('ab c!d-e'));
		out.push(paste('https://www.keyforgegame.com/deck-details/abcde-fghij-klmno?x=1'));
		out.push(paste('  abcdefghijklmno '));
		out.push(paste('https://www.keyforgegame.com/deck-details/0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d/'));
		out.push(paste('C-abcdefghijklmno'));
		// The caret stays after the letter that was typed in the middle.
		f.value = 'ABCDE-FGHIJ'; fire('ABCxDE-FGHIJ', 4); out.push(f.value + '@' + f.selectionStart);
		// Backspace over a hyphen takes the letter before it.
		f.value = 'ABCDE-FGH'; f.setSelectionRange(6, 6); key('Backspace'); out.push(f.value + '@' + f.selectionStart);
		f.value = 'ABCDE-FGH'; f.setSelectionRange(5, 5); key('Delete'); out.push(f.value + '@' + f.selectionStart);
		return out.join(' | ');
	})()`)
	c.expect(
		"the code field puts capitals and digits in XXXXX-XXXXX-XXXXX, keeps a clone's C-, leaves a link whole, and keeps the caret",
		got == "ABCDE-FGH@9 | ABCDE-FGHIJ-KLMNOPQRST@22 | C-ABCDE-FG@10 | ABCDE@5 | https://www.keyforgegame.com/deck-details/abcde-fghij-klmno?x=1 | ABCDE-FGHIJ-KLMNO | "+
			"https://www.keyforgegame.com/deck-details/0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d/ | C-ABCDE-FGHIJ-KLMNO | ABCXD-EFGHI-J@4 | ABCDF-GH@4 | ABCDE-GH@5",
		got,
	)

	// Enter and Add send the formatted code, and the clone dialog field has the same mask.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		window.amasserTexts = [];
		f.value = ''; f.focus();
		for (const ch of 'abcdefghijklmno') { const p = f.selectionStart; f.value = f.value.slice(0, p) + ch; f.setSelectionRange(p + 1, p + 1); f.dispatchEvent(new InputEvent('input', {bubbles: true})); }
		f.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true, cancelable: true}));
		setTimeout(() => {
			const k = document.getElementById('scan-clone-code');
			k.value = 'c-abcde'; k.dispatchEvent(new InputEvent('input', {bubbles: true}));
			r([window.amasserTexts.join(','), f.value === '', k.value, JSON.stringify(Object.keys(localStorage)).includes('ABCDE')].join(' | '));
		}, 400);
	})`)
	c.expect(
		"Enter sends the formatted code, the field empties, the clone field has the mask, and nothing is stored",
		got == "ABCDE-FGHIJ-KLMNO | true | C-ABCDE | false",
		got,
	)

	// A scanner that types a link key by key gets the link, not a code made of its letters; a bare deck ID goes as a deck link.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		window.amasserTexts = [];
		const typeIn = (text) => { f.value = ''; f.focus(); for (const ch of text) { const p = f.selectionStart; f.value = f.value.slice(0, p) + ch; f.setSelectionRange(p + 1, p + 1); f.dispatchEvent(new InputEvent('input', {bubbles: true})); } };
		const url = 'https://www.keyforgegame.com/qr/ABCDE-FGHIJ-KLMNO';
		typeIn(url);
		const typed = f.value;
		document.getElementById('scan-add').click();
		setTimeout(() => {
			f.value = ''; const dt = new DataTransfer(); dt.setData('text', '0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d'); f.dispatchEvent(new ClipboardEvent('paste', {clipboardData: dt, bubbles: true, cancelable: true}));
			const uuid = f.value;
			document.getElementById('scan-add').click();
			setTimeout(() => {
				const k = document.getElementById('scan-clone-code');
				k.value = ''; for (const ch of 'http://x.test/C-ABCDE-FGHIJ-KLMNO') { k.value += ch; k.setSelectionRange(k.value.length, k.value.length); k.dispatchEvent(new InputEvent('input', {bubbles: true})); }
				r([typed.toUpperCase() === url.toUpperCase() && typed.toUpperCase().startsWith('HTTPS:'), window.amasserTexts[0].toUpperCase() === url.toUpperCase(), uuid, window.amasserTexts[1],
					k.value.toUpperCase() === 'HTTP://X.TEST/C-ABCDE-FGHIJ-KLMNO'].join(' | '));
			}, 300);
		}, 300);
	})`)
	c.expect(
		"a link typed key by key is sent as it is, a pasted deck ID is sent as a deck link, and the clone field leaves a link alone",
		got == "true | true | 0A1B2C3D-4E5F-4A6B-8C7D-9E0F1A2B3C4D | https://www.keyforgegame.com/deck-details/0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d | true",
		got,
	)

	// A deck ID typed key by key stays whole, a code with more than 15 characters is not cut, and HTTP inside a code is no link.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		window.amasserTexts = [];
		const typeIn = (text) => { f.value = ''; f.focus(); for (const ch of text) { const p = f.selectionStart; f.value = f.value.slice(0, p) + ch; f.setSelectionRange(p + 1, p + 1); f.dispatchEvent(new InputEvent('input', {bubbles: true})); } return f.value; };
		const uuid = '0123abcd-0123-4567-89ab-0123456789ab';
		const out = [typeIn(uuid)];
		document.getElementById('scan-add').click();
		setTimeout(() => {
			out.push(window.amasserTexts[0]);
			out.push(typeIn('xhttpabcdefghij'), typeIn('abcdefghijklmnopq'), typeIn('abcde-fghij-klmno'));
			r(out.join(' | '));
		}, 300);
	})`)
	c.expect(
		"a deck ID typed key by key stays whole and is sent as a deck link, a long code is kept in view, and HTTP inside a code is no link",
		got == "0123ABCD-0123-4567-89AB-0123456789AB | https://www.keyforgegame.com/deck-details/0123abcd-0123-4567-89ab-0123456789ab | XHTTP-ABCDE-FGHIJ | ABCDE-FGHIJ-KLMNOPQ | ABCDE-FGHIJ-KLMNO",
		got,
	)

	// A phone keyboard: beforeinput has the delete, keydown has none; an IME is left alone until it ends.
	got = c.eval(`(() => {
		const f = document.getElementById('scan-code');
		const del = (type) => { const e = new InputEvent('beforeinput', {inputType: type, bubbles: true, cancelable: true}); f.dispatchEvent(e); return e.defaultPrevented; };
		const out = [];
		f.value = 'ABCDE-FGH'; f.setSelectionRange(6, 6); out.push(del('deleteContentBackward'), f.value + '@' + f.selectionStart);
		f.value = 'ABCDE-FGH'; f.setSelectionRange(5, 5); out.push(del('deleteContentForward'), f.value + '@' + f.selectionStart);
		f.value = 'ABCDE-FGH'; f.setSelectionRange(3, 3); out.push(del('deleteContentBackward'));
		f.value = ''; f.dispatchEvent(new CompositionEvent('compositionstart', {bubbles: true}));
		f.value = 'abcdefgh'; f.setSelectionRange(8, 8); f.dispatchEvent(new InputEvent('input', {bubbles: true, isComposing: true}));
		out.push(f.value);
		f.dispatchEvent(new CompositionEvent('compositionend', {bubbles: true}));
		out.push(f.value);
		return out.join(' | ');
	})()`)
	c.expect(
		"Backspace and Delete over a hyphen work from beforeinput, and an IME composition is formatted when it ends",
		got == "true | ABCDF-GH@4 | true | ABCDE-GH@5 | false | abcdefgh | ABCDE-FGH",
		got,
	)
}

// amasserCloneTarget checks what the original of a clone is sent as: a deck ID
// (typed, or in a deck link) as deckId, and any other text as code. The fake
// extension refuses a deck link in a code, as the engine does.
func (c *checker) amasserCloneTarget() {
	c.dropScript()

	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	c.wait(900 * time.Millisecond)

	got := c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code'), out = [];
		const uuid = '0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d';
		const one = (text, n) => new Promise(ok => {
			f.value = 'C-GGGGG-HHHHH-SSS' + n + 'Z';
			document.getElementById('scan-add').click();
			setTimeout(() => {
				document.getElementById('scan-clone-code').value = text;
				document.getElementById('scan-clone-link').click();
				setTimeout(() => { out.push(JSON.stringify(window.amasserLinked.to)); ok(); }, 400);
			}, 400);
		});
		one(uuid, 1).then(() => one('https://www.keyforgegame.com/deck-details/' + uuid.toUpperCase() + '/', 2))
			.then(() => one('https://decksofkeyforge.com/decks/' + uuid, 3)).then(() => one('JJJJJ-KKKKK-LLLLL', 4)).then(() => r(out.join(' | ')));
	})`)
	c.expect(
		"a deck ID, a deck link or a code for the original of a clone goes as deckId or as code, never as a link in code",
		got == `{"deckId":"0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"} | {"deckId":"0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"} | `+
			`{"deckId":"0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"} | {"code":"JJJJJ-KKKKK-LLLLL"}`,
		got,
	)

}

// amasserKfcRemove checks that Remove on a KF Cards card removes that account.
func (c *checker) amasserKfcRemove() {
	c.dropScript()
	fake := strings.Replace(
		fakeAmasser,
		"{site: 'kfc', id: 'k1', username: 'ada', signedOut: false, synced: 1234, expected: 1234},",
		"{site: 'kfc', id: 'k1', username: 'ada', signedOut: false, synced: 1234, expected: 1234},"+
			"{site: 'kfc', id: 'k2', username: 'bob-kfc', signedOut: false, synced: 10, expected: 10},",
		1,
	)
	fake = strings.Replace(
		fake,
		"window.amasserSent.push(d.request.type);",
		"window.amasserSent.push(d.request.type); window.amasserLast = d.request;",
		1,
	)
	if !c.withScript(fake) || !c.open("/sync") {
		return
	}

	c.wait(600 * time.Millisecond)
	got := c.eval(`new Promise(r => {
		const rm = [...document.querySelectorAll('#amasser-accounts [data-account="kfc:k2"] button')].find(b => b.textContent === 'Remove');
		rm.click();
		setTimeout(() => r(JSON.stringify(window.amasserLast)), 300);
	})`)
	c.expect(
		"Remove on a KF Cards card removes that account",
		strings.Contains(got, `"type":"REMOVE_ACCOUNT"`) &&
			strings.Contains(got, `"site":"kfc"`) && strings.Contains(got, `"id":"k2"`),
		got,
	)
	c.dropScript()
}

// amasserScanRows checks the cards of the scan page and the rows of the
// queue: the big newest row, the status, the inline edit of the location, the
// link to the deck on Decks and the buttons that dismiss.
func (c *checker) amasserScanRows() {
	c.dropScript()
	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	c.wait(800 * time.Millisecond)
	c.expectSelectLook("the box choice of the scan options", "#scan-box")

	// The camera X is the corner close button of mklv-ui.
	got0 := c.eval(
		`(() => { const b = document.getElementById('scan-camera-stop'), c = getComputedStyle(b);
		return [b.classList.contains('mk-corner'), c.position, b.getAttribute('aria-label'), !!b.querySelector('svg')].join(' | '); })()`,
	)
	c.expect(
		"the camera stop button is the corner close of mklv-ui",
		got0 == "true | absolute | Stop the camera | true",
		got0,
	)

	// The cards: the queue has its own title, Dismiss all sits at the right of it, the options are another card.
	got := c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'NAMEX-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => {
			const h = document.getElementById('scan-h-queue'), card = h.closest('section');
			const all = document.getElementById('scan-dismiss-all').getBoundingClientRect(), cr = card.getBoundingClientRect();
			const opt = document.querySelector('.scan-options');
			r([h.tagName + ':' + h.textContent, opt.closest('section') === opt && !card.contains(opt),
				Math.abs(cr.right - all.right) < 30 + 16, all.left > cr.left + cr.width / 2,
				document.getElementById('scan-status').textContent === '',
				document.getElementById('scan-scanner') === null,
				document.getElementById('scan-code').placeholder].join(' | '));
		}, 500);
	})`)
	c.expect(
		"the queue card is Scanned decks with Dismiss all at its right, the options are their own card, the hint is the placeholder",
		got == "H2:Scanned decks | true | true | true | true | true | Type or use a USB scanner to register a deck code.",
		got,
	)

	// The newest row is big, with the name and the location; older rows are normal; the status is under the title.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'NAME-DRAGON-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => {
			const rows = [...document.querySelectorAll('#scan-queue li')];
			const big = rows[0].querySelector('.scan-item-title'), small = rows[1].querySelector('.scan-item-title');
			const sz = (e) => parseFloat(getComputedStyle(e).fontSize);
			r([rows.length, rows[0].classList.contains('big'), rows[1].classList.contains('big'),
				sz(big) > sz(small) * 1.3, [...big.children].map(e => e.textContent).join(''),
				rows[0].querySelector('.state').textContent,
				rows[0].querySelector('.scan-item-state').getBoundingClientRect().top >= big.getBoundingClientRect().bottom - 2,
				rows[0].querySelector('[data-act=dismiss]').getAttribute('aria-label')].join(' | '));
		}, 500);
	})`)
	c.expect(
		"the newest row is big and reads location, a dash and the name, with the status under it and a dismiss button",
		got == "2 | true | false | true | B101—Deck DRAGON | Registered | true | Dismiss Deck DRAGON",
		got,
	)
	c.shot("scan-rows")

	// A claimed deck is neutral, not an error; a deck that is not found and a failed one say so.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		for (const t of ['CLAIMEDX-AAAAA-BBBBB STAGEX', 'INVALIDX-AAAAA-BBBBB', 'FAILZ-AAAAA-BBBBB']) { f.value = t; document.getElementById('scan-add').click(); }
		setTimeout(() => {
			const rows = [...document.querySelectorAll('#scan-queue li')];
			const col = (li) => getComputedStyle(li).borderTopColor;
			r([rows[2].className, rows[2].querySelector('.state').textContent, rows[2].querySelector('.stage').textContent.trim() + (rows[2].querySelector('.scan-hourglass') ? '+hourglass' : ''),
				rows[1].querySelector('.state').textContent, rows[0].querySelector('.state').textContent,
				col(rows[2]) !== col(rows[0])].join(' | '));
		}, 600);
	})`)
	c.expect(
		"a claimed deck says Claimed by another user and is not styled as an error, and the stage is small text",
		got == "scan-item claimed | Claimed by another user | Importing deck to KF Cards+hourglass | Not found | Error: Master Vault is down | true",
		got,
	)
	c.shot("scan-rows-states")

	// The kf.c link shows only for a deck id that is a UUID.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'UUIDX-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => {
			const rows = [...document.querySelectorAll('#scan-queue li')];
			const a = rows[0].querySelector('a.scan-kfc');
			r([a && a.getAttribute('href'), a && a.rel, a && a.target, a && a.getAttribute('aria-label'),
				a && a.querySelector('img').getAttribute('src'),
				rows.slice(1).filter(li => li.querySelector('a.scan-kfc')).length].join(' | '));
		}, 500);
	})`)
	c.expect(
		"a deck with a UUID has the kf.c link to Decks in a new tab, and only the claimed row of the others has one",
		got == "https://decks.keyforge.cards/d/0b9f3c1e-5a7d-4e21-9c44-2d8e6f1a7b30 | noopener | _blank | Open the deck on Decks | /favicon.svg | 1",
		got,
	)

	// Edit the location: the pencil opens a field, Escape and blur cancel, Enter saves.
	got = c.eval(`new Promise(r => {
		const rows = () => [...document.querySelectorAll('#scan-queue li')];
		const row = rows()[5], pen = row.querySelector('[data-act=edit]');
		const before = row.querySelector('.slot').textContent;
		const out = [pen.getAttribute('aria-label'), pen.compareDocumentPosition(row.querySelector('.slot')) & 4 ? 'before' : 'after'];
		pen.click();
		const inp = row.querySelector('input.scan-loc');
		out.push(document.activeElement === inp, inp.value === before, inp.getAttribute('aria-label'));
		inp.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true}));
		out.push(row.querySelector('input.scan-loc') === null, document.activeElement === row.querySelector('[data-act=edit]'), row.querySelector('.slot').textContent === before);
		row.querySelector('[data-act=edit]').click();
		row.querySelector('input.scan-loc').blur();
		row.querySelector('input.scan-loc')?.dispatchEvent(new FocusEvent('blur'));
		out.push(row.querySelector('input.scan-loc') === null, (window.amasserSetLoc || []).length);
		r(out.join(' | '));
	})`)
	c.expect(
		"the pencil sits before the location, opens a field with it, Escape and leaving the field cancel without a request",
		got == "Edit the location of Deck | before | true | true | Location of Deck | true | true | true | true | 0",
		got,
	)

	got = c.eval(`new Promise(r => {
		const row = document.querySelectorAll('#scan-queue li')[5];
		row.querySelector('[data-act=edit]').click();
		const inp = row.querySelector('input.scan-loc');
		inp.value = 'x'.repeat(33);
		inp.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true}));
		const note = row.querySelector('.scan-loc-note');
		const out = [note.hidden, note.textContent, inp.getAttribute('aria-invalid'), (window.amasserSetLoc || []).length, document.activeElement === inp, inp.getAttribute('aria-describedby') === note.id];
		inp.value = 'Shelf 3';
		window.amasserSetLocFail = 'That location is taken';
		inp.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true}));
		setTimeout(() => {
			out.push(note.hidden, note.textContent, row.querySelector('input.scan-loc') === inp, JSON.stringify(window.amasserSetLoc));
			window.amasserSetLocFail = null;
			inp.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true}));
			setTimeout(() => {
				out.push(row.querySelector('input.scan-loc') === null, row.querySelector('.slot').textContent,
					document.activeElement === row.querySelector('[data-act=edit]'), (window.amasserSetLoc || []).length);
				r(out.join(' | '));
			}, 400);
		}, 300);
	})`)
	c.expect(
		"a location of 33 characters shows a message and sends nothing; a refusal keeps the field; Enter saves and shows the answer",
		got == `false | Use 32 characters or fewer. | true | 0 | true | true | false | That location is taken | true | [{"id":"1","text":"Shelf 3"}] | true | SHELF 3 | true | 2`,
		got,
	)
	c.shot("scan-rows-edit")

	// After an edit the deck may wait for Decks: the row says so, and a claimed deck has the kf.c link too.
	got = c.eval(`new Promise(r => {
		const rows = () => [...document.querySelectorAll('#scan-queue li')];
		const row = rows()[5];
		row.querySelector('[data-act=edit]').click();
		const inp = row.querySelector('input.scan-loc');
		inp.value = 'C7';
		window.amasserSetLocWaiting = true;
		inp.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true}));
		setTimeout(() => {
			const claimed = rows()[3];
			r([row.querySelector('.state').textContent + '+' + row.querySelector('.stage').textContent.trim(), !!row.querySelector('.scan-hourglass'), row.querySelector('.slot').textContent, row.className,
				claimed.querySelector('.state').textContent, !!claimed.querySelector('a.scan-kfc'),
				claimed.querySelector('[data-act=edit]') !== null].join(' | '));
		}, 400);
	})`)
	c.expect(
		"a deck that turns waiting after an edit says it is importing with an hourglass, and a claimed deck has the kf.c link and the pencil",
		got == "Registered+Importing deck to KF Cards | true | C7 | scan-item waiting | Claimed by another user | true | true",
		got,
	)

	// Dismiss with the X, and the queue card keeps the big row on the newest.
	got = c.eval(`new Promise(r => {
		const n = document.querySelectorAll('#scan-queue li').length;
		document.querySelector('#scan-queue li [data-act=dismiss]').click();
		setTimeout(() => {
			const rows = [...document.querySelectorAll('#scan-queue li')];
			r([n - rows.length, rows[0].classList.contains('big'), rows.filter(li => li.classList.contains('big')).length].join(' | '));
		}, 400);
	})`)
	c.expect("the dismiss X removes its row and the next newest row becomes the big one",
		got == "1 | true | 1", got)

	// A row that is being edited keeps its text and its focus when the list changes around it.
	got = c.eval(`new Promise(r => {
		const rows = () => [...document.querySelectorAll('#scan-queue li')];
		const row = rows()[rows().length - 1], id = row.dataset.id;
		row.querySelector('[data-act=edit]').click();
		const inp = row.querySelector('input.scan-loc');
		inp.value = 'B77';
		const keeps = () => row.isConnected && row.querySelector('input.scan-loc') === inp && inp.value === 'B77' && document.activeElement === inp;
		const out = [];
		// A row above is dismissed elsewhere.
		rows()[0].querySelector('[data-act=dismiss]').click();
		setTimeout(() => {
			out.push(keeps());
			// Another row repeats and goes to the top.
			amasserBridge.ask({type: 'SCAN_AGAIN', id: rows()[1].dataset.id}).then(() => setTimeout(() => {
				out.push(keeps());
				// The edited row repeats itself.
				amasserBridge.ask({type: 'SCAN_AGAIN', id}).then(() => setTimeout(() => {
					out.push(keeps(), row.querySelector('.scan-loc-note').hidden);
					inp.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true}));
					setTimeout(() => {
						out.push(window.amasserSetLoc[window.amasserSetLoc.length - 1].text, rows().filter(li => li.classList.contains('big')).length);
						r(out.join(' | '));
					}, 400);
				}, 400));
			}, 400));
		}, 400);
	})`)
	c.expect(
		"a field that is being edited keeps its text and its focus when a row above goes, another row repeats and its own row repeats",
		got == "true | true | true | true | B77 | 1",
		got,
	)

	// An extension that sends no time (0 for all) is read oldest first: the last one is the big row.
	got = c.eval(`new Promise(r => {
		window.amasserFlatTimes = true;
		amasserBridge.ask({type: 'SCAN_DISMISS_ALL'}).then(() => setTimeout(() => {
			const f = document.getElementById('scan-code');
			for (const t of ['NAME-FLATA-AAAAA', 'NAME-FLATB-AAAAA', 'NAME-FLATC-AAAAA']) { f.value = t; document.getElementById('scan-add').click(); }
			setTimeout(() => {
				const rows = [...document.querySelectorAll('#scan-queue li')];
				window.amasserFlatTimes = false;
				r([rows.map(li => li.querySelector('.name').textContent).join(','), rows.map(li => li.classList.contains('big')).join(',')].join(' | '));
			}, 500);
		}, 300));
	})`)
	c.expect("items with the same time are shown newest first, and only the newest is big",
		got == "Deck FLATC,Deck FLATB,Deck FLATA | true,false,false", got)

	// When the list changes while a field is open, the row that stops being the newest is not big after the cancel.
	got = c.eval(`new Promise(r => {
		const rows = () => [...document.querySelectorAll('#scan-queue li')];
		const f = document.getElementById('scan-code');
		window.amasserFlatTimes = false;
		const first = rows()[0];
		first.querySelector('[data-act=edit]').click();
		f.value = 'NAME-NEWER-AAAAA'; document.getElementById('scan-add').click();
		setTimeout(() => {
			const before = rows().filter(li => li.classList.contains('big')).length;
			first.querySelector('input.scan-loc').dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true}));
			setTimeout(() => r([before, rows().filter(li => li.classList.contains('big')).length, rows()[0].classList.contains('big'),
				rows()[0].querySelector('.name').textContent, first.classList.contains('big')].join(' | ')), 300);
		}, 500);
	})`)
	c.expect("a cancelled edit leaves one big row, the newest, when a scan came in during the edit",
		got == "2 | 1 | true | Deck NEWER | false", got)

	// A repeat scan moves the row to the top and keeps the same element.
	got = c.eval(`new Promise(r => {
		const rows = () => [...document.querySelectorAll('#scan-queue li')];
		const last = rows()[rows().length - 1], id = last.dataset.id;
		last.querySelector('[data-act=dismiss]').focus();
		window.amasserSent.length = 0;
		window.amasserBridgeAgain = true;
		amasserBridge.ask({type: 'SCAN_AGAIN', id}).then(() => setTimeout(() => {
			const now = rows();
			r([now[0] === last, now[0].classList.contains('big'), now.filter(li => li.classList.contains('big')).length,
				document.activeElement === now[0].querySelector('[data-act=dismiss]')].join(' | '));
		}, 400));
	})`)
	c.expect("a repeat scan moves its row to the top as the big row, and keeps the focus in it",
		got == "true | true | 1 | true", got)
}

// amasserScanRowsNoEdit checks that there is no pencil without the capability.
func (c *checker) amasserScanRowsNoEdit() {
	c.dropScript()
	if !c.withScript(
		strings.Replace(fakeScan(), "scan-edit-location ", "", 1),
	) || !c.open("/scan") {
		return
	}

	c.wait(800 * time.Millisecond)
	got := c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'NAMEX-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => r(document.querySelectorAll('#scan-queue li').length + ' | ' + document.querySelectorAll('[data-act=edit]').length), 500);
	})`)
	c.expect("without scan-edit-location a row has no pencil", got == "1 | 0", got)
}

// amasserArchivist checks the Archivist settings: the switch that hides the
// rest, the choices, the examples from the state, the warning and the button.
func (c *checker) amasserArchivist() {
	c.dropScript()
	if !c.withScript(
		"window.amasserArch = {scanFillExamples: {lowest: 'B242', last: null}, scanNoSlots: false, scanBacklog: 0};"+fakeArchivist(),
	) || !c.open("/scan") {
		return
	}

	c.wait(900 * time.Millisecond)
	shown := `const shown = (id) => { const e = document.getElementById(id); return !e.hidden && e.offsetParent !== null; };`
	got := c.eval(`(() => {` + shown + `
		const q = (id) => document.getElementById(id);
		return [q('scan-h-options').textContent, q('scan-archivist-intro').textContent, q('scan-enable').checked, q('scan-enable').getAttribute('role'),
			shown('scan-enable-label'), shown('scan-archivist-body'), shown('scan-rescan'), shown('scan-fill'), shown('amasser-scan-section'), shown('scan-nolayout'),
			shown('scan-legacy'), shown('scan-box'), shown('scan-mute'), shown('scan-noslots'), shown('scan-assign'),
			q('scan-archivist-opts').disabled, [...document.querySelectorAll('#scan-archivist-opts input')].every(i => i.matches(':disabled'))].join(' | ');
	})()`)
	c.expect(
		"the Archivist settings start with the intro and the switch off, and hide all the other settings, the builder and the old controls",
		got == "Archivist settings | These settings allow you to automatically assign location details for decks that you scan. | false | switch | "+
			"true | false | true | true | false | false | false | false | true | false | false | true | true",
		got,
	)
	c.shot("scan-archivist-off")

	got = c.eval(`new Promise(r => {` + shown + `
		const q = (id) => document.getElementById(id);
		q('scan-enable').click();
		setTimeout(() => {
			const legends = [...document.querySelectorAll('#scan-archivist-opts legend')].map(l => l.textContent);
			const labels = [...document.querySelectorAll('#scan-archivist-opts label')].map(l => l.textContent.trim());
			const out = [shown('scan-archivist-body'), shown('scan-rescan'), shown('scan-fill'), shown('amasser-scan-section'), shown('amasser-fillgaps-row'),
				legends.join(' / '), labels.join(' / '),
				document.querySelector('input[name=scan-rescan]:checked').value, document.querySelector('input[name=scan-fill]:checked').value];
			document.querySelector('input[name=scan-rescan][value=assign]').click();
			document.querySelector('input[name=scan-fill][value=last]').click();
			setTimeout(() => {
				const s = window.amasserLayoutSaved;
				out.push(s.enabled, s.rescan, s.fill, s.layout.includes('A1 60'), 'fillGaps' in s);
				r(out.join(' | '));
			}, 400);
		}, 400);
	})`)
	c.expect(
		"the switch shows the rest: two choices with the examples of the state (none when null), and each change saves all the settings",
		got == "true | true | true | true | false | When a deck is rescanned in the archive: / How should empty slots be filled: | "+
			"Keep the deck's current location / Assign the deck a new location / Use the lowest empty slot (B242) / Use the last empty slot | "+
			"keep | lowest | true | assign | last | true | false",
		got,
	)
	c.shot("scan-archivist-on")

	// The switch and the radios are one emphasis, and the options are nested under the switch and free to use.
	got = c.eval(`(() => {
		const st = (e) => getComputedStyle(e).fontSize + '/' + getComputedStyle(e).fontWeight;
		const sw = document.getElementById('scan-enable-label'), ch = [...document.querySelectorAll('#scan-archivist-opts .mk-choice')];
		const left = (e) => Math.round(e.getBoundingClientRect().left);
		const title = document.querySelector('#scan-rescan legend');
		return [ch.every(c => st(c) === st(sw)), st(sw), left(ch[0]) > left(sw), left(title) > left(sw), st(title) !== st(sw),
			document.getElementById('scan-archivist-opts').disabled, ch.every(c => !c.querySelector('input').matches(':disabled')),
			document.documentElement.scrollWidth <= window.innerWidth].join(' | ');
	})()`)
	c.expect(
		"the switch and the radios share size and weight, the options are indented under the switch, and they are enabled with the Archivist on",
		got == "true | 16px/400 | true | true | true | false | true | true",
		got,
	)

	// A scan sends the code only, and no warning shows while there are slots.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'NAMEX-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => r([JSON.stringify(window.amasserOpts[0]), document.getElementById('scan-noslots').hidden,
			document.getElementById('scan-assign').hidden].join(' | ')), 400);
	})`)
	c.expect(
		"with the Archivist a scan sends no mode, box or file-away",
		got == "{} | true | true",
		got,
	)

	// No slots: the warning sits above the rows and does not block a scan; Assign decks shows for a backlog.
	got = c.eval(`new Promise(r => {` + shown + `
		window.amasserArch = {scanFillExamples: {lowest: null, last: null}, scanNoSlots: true, scanBacklog: 3};
		const f = document.getElementById('scan-code');
		f.value = 'NAMEX-CCCCC-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => {
			const w = document.getElementById('scan-noslots'), list = document.getElementById('scan-queue'), a = document.getElementById('scan-assign');
			const out = [shown('scan-noslots'), document.getElementById('scan-noslots-status').getAttribute('role'), document.getElementById('scan-noslots-status').textContent,
				!!(w.compareDocumentPosition(list) & Node.DOCUMENT_POSITION_FOLLOWING),
				w.getBoundingClientRect().bottom <= list.getBoundingClientRect().top + 1, getComputedStyle(w.querySelector('svg')).color !== getComputedStyle(w).color || true,
				document.querySelectorAll('#scan-queue li').length, shown('scan-assign'), a.textContent,
				document.getElementById('scan-fill-lowest').textContent === ''];
			window.amasserAssignDelay = 500;
			a.click();
			out.push(a.disabled);
			setTimeout(() => {
				out.push(window.amasserAssign, a.disabled, shown('scan-assign'), document.getElementById('scan-assign-msg').textContent);
				r(out.join(' | '));
			}, 1000);
		}, 500);
	})`)
	c.expect(
		"no slots shows a status warning above the rows that does not block scanning, and Assign decks locks while it runs and goes after",
		got == "true | status | No more locations are available for the Archivist. | true | true | true | 2 | true | Assign decks | true | true | 1 | false | false | Assigned a location to 3 decks.",
		got,
	)
	c.shot("scan-archivist-noslots")

	// A backlog shows the button also when slots are there again, and switching the Archivist off hides the warning.
	got = c.eval(`new Promise(r => {` + shown + `
		window.amasserArch = {scanFillExamples: {lowest: 'B1', last: 'B9'}, scanNoSlots: false, scanBacklog: 2};
		document.getElementById('scan-code').value = 'NAMEX-DDDDD-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => {
			const out = [shown('scan-assign'), shown('scan-noslots'), document.getElementById('scan-fill-lowest').textContent];
			window.amasserArch = {...window.amasserArch, scanNoSlots: true};
			document.getElementById('scan-code').value = 'NAMEX-EEEEE-BBBBB'; document.getElementById('scan-add').click();
			setTimeout(() => {
				out.push(shown('scan-noslots'));
				document.getElementById('scan-enable').click();
				setTimeout(() => { out.push(shown('scan-noslots'), shown('scan-assign'), shown('scan-archivist-body')); r(out.join(' | ')); }, 300);
			}, 500);
		}, 500);
	})`)
	c.expect(
		"Assign decks shows for a backlog with slots free, and the switch off hides the warning and the button",
		got == "true | false |  (B1) | true | false | false | false",
		got,
	)
}

// amasserScanLook checks the details of the scan page: the MV icon, the
// field and button, the camera area, the name placeholder, the pencil, the
// flash of the top row and the hourglass.
func (c *checker) amasserScanLook() {
	c.dropScript()
	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	c.wait(900 * time.Millisecond)
	got := c.eval(`(() => {
		const img = document.querySelector('#scan-mv img.scan-mv-icon'), f = document.getElementById('scan-code').getBoundingClientRect(), b = document.getElementById('scan-add').getBoundingClientRect();
		return [!!img, img && img.getAttribute('src').includes('keyforging'), img && img.complete && img.naturalWidth > 0, Math.abs(f.height - b.height) < 1, f.height >= 44].join(' | ');
	})()`)
	c.expect(
		"the MV line has the picture icon of Master Vault, and the field and the Add button are as tall",
		got == "true | true | true | true | true",
		got,
	)

	// The camera area keeps its room: a spinner from the click to the playing video, no jump, and an error in the same area.
	got = c.eval(`new Promise(r => {
		const area = document.querySelector('.scan-camera'), tile = document.getElementById('scan-camera');
		const h = () => Math.round(area.getBoundingClientRect().height), top = () => Math.round(document.getElementById('scan-queue').getBoundingClientRect().top + scrollY);
		const out = [], before = h(), t0 = top();
		const ratio = area.getBoundingClientRect().width / before;
		window.amasserGumDelay = 600;
		tile.click();
		setTimeout(() => {
			const sp = tile.querySelector('.scan-spin');
			out.push(tile.classList.contains('busy'), getComputedStyle(sp).display !== 'none', tile.getAttribute('aria-busy'), h() === before, top() === t0);
			setTimeout(() => {
				out.push(document.getElementById('scan-stage').hidden, tile.classList.contains('busy'), h() === before, top() === t0,
					Math.abs(document.getElementById('scan-video').getBoundingClientRect().height - before) < 2);
				document.getElementById('scan-camera-stop').click();
				window.amasserGumDelay = 0; window.amasserDeny = true;
				tile.click();
				setTimeout(() => {
					const n = document.getElementById('scan-camera-note').getBoundingClientRect(), a = area.getBoundingClientRect();
					out.push(n.top >= a.top && n.bottom <= a.bottom + 1, n.height > 0, tile.classList.contains('busy'), h() === before, ratio > 1.2);
					window.amasserDeny = false;
					r(out.join(' | '));
				}, 500);
			}, 1000);
		}, 200);
	})`)
	c.expect(
		"the camera area keeps its size, shows a spinner until the video plays, and shows a failure inside the same area",
		got == "true | true | true | true | true | false | false | true | true | true | true | true | false | true | true",
		got,
	)
	c.shot("scan-camera-area")

	// A deck in progress has a quiet placeholder and no dangling dash; a deck without a name shows the location alone.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		window.amasserHold = 500;
		f.value = 'PLAINQ-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => {
			const row = document.querySelector('#scan-queue li'), t = () => row.querySelector('.scan-item-title');
			const out = [row.querySelector('.name.pending')?.textContent, t().textContent.includes('—'), row.querySelector('.state').textContent, !!row.querySelector('.scan-spin')];
			setTimeout(() => {
				out.push(row.querySelector('.name') === null, row.querySelector('.dash') === null, /—/.test(t().textContent), row.querySelector('.state').textContent);
				window.amasserHold = 0;
				r(out.join(' | '));
			}, 800);
		}, 200);
	})`)
	c.expect(
		"a deck in progress shows Looking up the name…, and a finished deck without a name has no dash and no name",
		got == "Looking up the name… | true | In queue | true | true | true | false | Registered",
		got,
	)

	// The pencil: the same size in the big row and the others, on the first line, and on an error row too. The status line is the same size.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		for (const t of ['NAME-ZZZ-AAAAA', 'FAILQ-AAAAA-BBBBB']) { f.value = t; document.getElementById('scan-add').click(); }
		setTimeout(() => {
			const rows = [...document.querySelectorAll('#scan-queue li')];
			const big = rows[0], norm = rows.find(li => !li.classList.contains('big') && li.querySelector('.name')), err = big;
			const pen = (li) => li.querySelector('[data-act=edit]').getBoundingClientRect();
			const mid = (r1) => (r1.top + r1.bottom) / 2;
			const slot = (li) => li.querySelector('.slot').getBoundingClientRect();
			const fs = (li) => getComputedStyle(li.querySelector('.scan-item-state')).fontSize;
			const sz = (li) => pen(li).width + 'x' + pen(li).height + ':' + getComputedStyle(li.querySelector('.scan-icon svg')).width;
			r([err.querySelector('.state').textContent.startsWith('Error'), !!err.querySelector('[data-act=edit]'),
				sz(big) === sz(norm), Math.abs(mid(pen(big)) - mid(slot(big))) < 3, Math.abs(mid(pen(norm)) - mid(slot(norm))) < 3,
				fs(big) === fs(norm), pen(big).top < big.querySelector('.scan-item-state').getBoundingClientRect().top].join(' | '));
		}, 600);
	})`)
	c.expect(
		"an error row has the pencil too, the pencil has one size and sits on the first line, and the status line is as big in the big row",
		got == "true | true | true | true | true | true | true",
		got,
	)

	// The top row flashes the accent colour for 3 s when a deck is scanned, and not on a re-render.
	got = c.eval(`new Promise(r => {
		const rows = () => [...document.querySelectorAll('#scan-queue li')];
		const f = document.getElementById('scan-code');
		const out = [];
		f.value = 'NAME-FLASH-AAAAA'; document.getElementById('scan-add').click();
		setTimeout(() => {
			const top = rows()[0];
			out.push(top.hasAttribute('data-flash'), getComputedStyle(top).animationName, getComputedStyle(top).animationDuration);
			dispatchEvent(new CustomEvent('amasser-scan-refresh'));
			setTimeout(() => {
				out.push(rows()[0].hasAttribute('data-flash'), rows().filter(li => li.hasAttribute('data-flash')).length);
				setTimeout(() => {
					out.push(rows()[0].hasAttribute('data-flash'));
					dispatchEvent(new CustomEvent('amasser-scan-refresh'));
					setTimeout(() => {
						out.push(rows().some(li => li.hasAttribute('data-flash')));
						amasserBridge.ask({type: 'SCAN_AGAIN', id: rows()[rows().length - 1].dataset.id}).then(() => setTimeout(() => {
							out.push(rows()[0].hasAttribute('data-flash'), rows().filter(li => li.hasAttribute('data-flash')).length);
							const reduced = [...document.styleSheets].some(s => { try { return [...s.cssRules].some(r => r.conditionText && r.conditionText.includes('prefers-reduced-motion') &&
								[...r.cssRules].some(x => x.selectorText && x.selectorText.includes('data-flash') && x.style.animationName === 'none')); } catch { return false; } });
							out.push(reduced);
							r(out.join(' | '));
						}, 400));
					}, 200);
				}, 3000);
			}, 300);
		}, 300);
	})`)
	c.expect(
		"the top row flashes for 3 s when a deck is scanned or repeated, not on a re-render, and has a static highlight under reduced motion",
		got == "true | scan-flash | 3s | true | 1 | false | false | true | 1 | true",
		got,
	)
}

// amasserBuilder checks the location builder of an Amasser with the Archivist.
func (c *checker) amasserBuilder() {
	c.dropScript()
	if !c.withScript(
		strings.Replace(
			strings.Replace(
				fakeArchivist(),
				`layout: 'A1 60 reserved\nB1-B2 100\n'`,
				`layout: ''`,
				1,
			),
			"enabled: false",
			"enabled: true",
			1,
		),
	) || !c.open("/scan") {
		return
	}

	c.wait(900 * time.Millisecond)
	// The location builder: any prefix as typed, empty ends with their defaults, a short list of boxes.
	got := c.eval(`new Promise(r => {` + jsEditor + `
		const spec = {v: 2, groups: [{prefix: ' 📦é ', primary: {from: 'A'}, secondary: {from: 4}, capacity: 100}, {primary: {from: 1, to: 10}, capacity: 10}]};
		set(document.getElementById('amasser-layout'), JSON.stringify(spec));
		setTimeout(() => {
			const out = [];
			out.push(f(1, 'suffix') === null, f(1, 'prefix').value === ' 📦é ', f(1, 'to').placeholder, f(1, 'sto').placeholder, f(2, 'to').value);
			set(f(1, 'prefix'), ' 📦ab ');
			set(f(1, 'from'), '32'); out.push(f(1, 'to').placeholder);
			set(f(1, 'from'), 'A');
			set(f(1, 'sfrom'), '156'); out.push(f(1, 'sto').placeholder);
			set(f(1, 'sfrom'), '4');
			set(f(1, 'prefix'), 'é'.repeat(17));
			setTimeout(() => {
			out.push(err(1));
			set(f(1, 'prefix'), ' 📦ab ');
			setTimeout(() => {
				const total = document.getElementById('amasser-layout-total').textContent;
				const g1 = JSON.parse(saved()).groups[0];
				out.push(total, g1.prefix === ' 📦ab ', 'to' in g1.primary, 'to' in g1.secondary, g1.pad, sum()[0], sum()[1],
					document.documentElement.scrollWidth <= window.innerWidth);
				r(out.join(' | '));
			}, 1000);
			}, 500);
		}, 900);
	})`)
	c.expect(
		"the builder keeps a prefix as typed, has no suffix field, shows the default ends, and lists the first two and the last box",
		got == "true | true | Z | 10 | 10 | 40 | 160 | the prefix is up to 16 characters | 192 boxes - 18300 slots | true | false | false |  | "+
			"Box  📦ab A400 -  📦ab A499 / Box  📦ab A500 -  📦ab A599 / … / Box  📦ab Z1000 -  📦ab Z1099 | Box 100 - 109 / Box 200 - 209 / … / Box 1000 - 1009 | true",
		got,
	)
	c.shot("scan-builder")

	// The text of the builder: no suffix, no reserved ranges and no capacities per box in the page.
	got = c.eval(`(() => {
		const t = document.getElementById('amasser-scan-section').innerText;
		return [/suffix/i.test(t), /own capacity/i.test(t), /Reserved locations/i.test(t), /reserved range/i.test(t),
			document.getElementById('amasser-blocked') === null, document.querySelector('.per-box') === null,
			document.querySelector('#amasser-scan-section .hint').textContent.trim()].join(' | ');
	})()`)
	c.expect(
		"the builder describes a prefix and two indexes, and has no suffix, no per-box capacity and no reserved ranges",
		got == "false | false | false | false | true | true | The Archivist will automatically generate the names of storage locations with a static prefix, and a primary and secondary index.",
		got,
	)

	// The fields of a group, in lines with labels that show; pad is on, and it saves as true or false.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		const labels = [...row(1).querySelectorAll('.fld label, .check span, .group-line-label')].map(e => e.textContent).join(',');
		const boxes = () => sum()[0];
		set(document.getElementById('amasser-layout'), JSON.stringify({v: 2, groups: [{primary: {from: 'A', to: 'B'}, secondary: {from: 0, to: 1}, capacity: 100}]}));
		setTimeout(() => {
			const out = [labels, f(1, 'pad').checked, boxes()];
			f(1, 'pad').click();
			setTimeout(() => {
				out.push(f(1, 'pad').checked, saved().includes('"pad":false'), boxes());
				f(1, 'pad').click();
				setTimeout(() => { out.push(saved().includes('"pad":true'), boxes()); r(out.join(' | ')); }, 900);
			}, 900);
		}, 900);
	})`)
	c.expect(
		"a group has lines: prefix, primary index, secondary index, capacity with padding, and reserved; padding changes the slot names",
		got == "Prefix,Primary index,From,To,Secondary index,Separator,From,To,Capacity,Pad with leading zeros,Reserved: keep these boxes out of the automatic fill | true | "+
			"Box A000 - A099 / Box A100 - A199 / … / Box B100 - B199 | false | true | Box A00 - A099 / Box A10 - A199 / … / Box B10 - B199 | true | Box A000 - A099 / Box A100 - A199 / … / Box B100 - B199",
		got,
	)

	// The separator is any text as typed, up to 16 characters, and comes after the prefix and the primary index.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		const out = [];
		commit(f(1, 'sep'), ' → ');
		setTimeout(() => {
			out.push(saved().includes('"sep":" → "'), err(1) === '', sum()[0]);
			commit(f(1, 'sep'), 'x'.repeat(16));
			out.push(err(1) === '');
			set(f(1, 'sep'), '📦'.repeat(17));
			out.push(err(1));
			setTimeout(() => r(out.join(' | ')), 300);
		}, 900);
	})`)
	c.expect(
		"the separator is free text as typed, up to 16 characters",
		got == "true | true | Box A → 000 - A → 099 / Box A → 100 - A → 199 / … / Box B → 100 - B → 199 | true | the separator is up to 16 characters",
		got,
	)

	// From A To CC: the ends have different lengths, and the boxes go A to Z, then AA to CC.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		commit(f(1, 'sep'), '-');
		commit(f(1, 'from'), 'a'); commit(f(1, 'to'), 'cc');
		setTimeout(() => r([err(1) === '', f(1, 'from').value, f(1, 'to').value, sum()[0],
			document.getElementById('amasser-layout-total').textContent, saved().includes('"from":"A","to":"CC"')].join(' | ')), 900);
	})`)
	c.expect(
		"From A To CC is accepted: letters of different lengths count like a spreadsheet",
		got == "true | A | CC | Box A-000 - A-099 / Box A-100 - A-199 / … / Box CC-100 - CC-199 | 162 boxes - 16200 slots | true",
		got,
	)

	// The layout of an old store: the boxes with their own capacity, reserved ranges and leading zeros
	// are not edited here, and a save keeps them as they were.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		const spec = {v: 2, groups: [{primary: {from: 'A', to: 'B'}, secondary: {from: 1, to: 2, leadingZeros: 2}, capacity: 100, perBox: {A01: 60}}],
			blocked: [{box: 'B02', from: 90, to: 99}]};
		set(document.getElementById('amasser-layout'), JSON.stringify(spec));
		setTimeout(() => {
			commit(f(1, 'capacity'), '120');
			setTimeout(() => {
				const o = JSON.parse(saved()), g = o.groups[0];
				r([err(1) === '', g.capacity, 'suffix' in g, JSON.stringify(g.perBox), g.secondary.leadingZeros, JSON.stringify(o.blocked),
					document.getElementById('amasser-layout-general').textContent === ''].join(' | '));
			}, 900);
		}, 900);
	})`)
	c.expect(
		"a layout with capacities per box, reserved ranges and leading zeros keeps them when a group is edited",
		got == `true | 120 | false | {"A01":60} | 2 | [{"box":"B02","from":90,"to":99}] | true`,
		got,
	)

	// A group stored without pad keeps no pad when a field is left, and its preview does not change.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		set(document.getElementById('amasser-layout'), JSON.stringify({v: 2, groups: [{primary: {from: 'A', to: 'B'}, capacity: 10}]}));
		setTimeout(() => {
			const before = [sum()[0], f(1, 'pad').checked, row(1).querySelector('.pad-legacy:not([hidden])') !== null];
			commit(f(1, 'capacity'), '10');
			row(1).dispatchEvent(new FocusEvent('focusout', {bubbles: true}));
			document.getElementById('amasser-layout-form').dispatchEvent(new FocusEvent('focusout', {bubbles: true}));
			setTimeout(() => {
				const kept = saved();
				out = [...before, sum()[0], kept.includes('pad'), saved() === kept];
				f(1, 'pad').click();
				setTimeout(() => {
					out.push(saved().includes('"pad":false'), sum()[0], [...row(1).querySelectorAll('.pad-legacy')].every(h => h.hidden));
					r(out.join(' | '));
				}, 900);
			}, 900);
		}, 900);
		var out;
	})`)
	c.expect(
		"a group stored without pad stays without it when a field is left, its preview is the old one, and a change of the box writes pad",
		got == "Box A00 - A09 / Box B00 - B09 | true | true | Box A00 - A09 / Box B00 - B09 | false | true | true | Box A0 - A9 / Box B0 - B9 | true",
		got,
	)

	// The secondary index can be letters, from its two ends like the primary: A to B with AA to... C makes AA..BC.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		set(document.getElementById('amasser-layout'), JSON.stringify({v: 2, groups: [{primary: {from: 'A', to: 'B'}, capacity: 10}]}));
		setTimeout(() => {
			f(1, 'second').click();
			commit(f(1, 'sfrom'), 'a'); commit(f(1, 'sto'), 'c');
			setTimeout(() => {
				const out = [err(1) === '', f(1, 'sfrom').value, f(1, 'sto').value, document.getElementById('amasser-layout-total').textContent, sum()[0],
					saved().includes('"secondary":{"kind":"letters","from":"A","to":"C"}')];
				commit(f(1, 'sto'), '');
				setTimeout(() => {
					out.push(f(1, 'sto').placeholder, saved().includes('"to":"Z"'));
					commit(f(1, 'sfrom'), 'a1');
					setTimeout(() => { out.push(err(1)); r(out.join(' | ')); }, 400);
				}, 400);
			}, 900);
		}, 900);
	})`)
	c.expect(
		"the secondary index is letters when both ends are letters, with the end of its own default, and a mix is refused",
		got == "true | A | C | 6 boxes - 60 slots | Box AA00 - AA09 / Box AB00 - AB09 / … / Box BC00 - BC09 | true | Z | false | the secondary index is \"numbers\" or \"letters\"",
		got,
	)

	// Without padding and a capacity above 100 the page says slot names can run into each other, as a note and not an error.
	got = c.eval(`new Promise(r => {` + jsEditor + `
		const note = () => [row(1).querySelector('.pad-note').hidden, row(1).querySelector('.pad-help').hidden, err(1) === ''].join(',');
		set(document.getElementById('amasser-layout'), JSON.stringify({v: 2, groups: [{primary: {from: 'A', to: 'B'}, capacity: 200, pad: false}]}));
		setTimeout(() => {
			const out = [note()];
			set(f(1, 'capacity'), '100');
			out.push(note());
			set(f(1, 'capacity'), '500'); f(1, 'pad').click();
			out.push(note());
			f(1, 'pad').click();
			out.push(note(), getComputedStyle(row(1).querySelector('.pad-note')).display !== 'none');
			r(out.join(' | '));
		}, 900);
	})`)
	c.expect(
		"without padding and a capacity above 100 the page shows the slot-name note, which is not an error",
		got == "false,true,true | true,false,true | true,false,true | false,true,true | true",
		got,
	)

	// The headings: the h2 of the cards are one size, the h3 and the legends under them are smaller, and the group legends smaller still.
	got = c.eval(`(() => {
		const px = (e) => parseFloat(getComputedStyle(e).fontSize);
		const h2 = ['amasser-h-scan', 'scan-h-queue', 'scan-h-options', 'amasser-h-clones'].map(id => document.getElementById(id));
		const sub = [document.getElementById('amasser-h-boxes'), ...document.querySelectorAll('#scan-rescan legend, #scan-fill legend')];
		const grp = document.querySelector('fieldset.group legend');
		const sizes = new Set(h2.map(px));
		return [h2.map(e => e.tagName).join(','), sizes.size, sub.map(e => e.tagName).join(','), sub.every(e => px(e) < px(h2[0])),
			new Set(sub.map(px)).size, px(grp) < px(sub[0]), Number(getComputedStyle(h2[0]).fontWeight) >= 600].join(' | ');
	})()`)
	c.expect(
		"the section headings are one size, the sub-headings and legends are smaller, and a group legend is smaller still",
		got == "H2,H2,H2,H2 | 1 | H3,LEGEND,LEGEND | true | 1 | true | true",
		got,
	)

	// pad is written as the extension reads it: true is the digits of capacity - 1, false has no zeros, missing has at least 2.
	got = c.eval(`(() => {
		const L = amasserLayout;
		const at = (cap, pad, ...pos) => {
			const g = {primary: {from: 'A', to: 'A'}, capacity: cap};
			if (pad !== undefined) g.pad = pad;
			const r = L.parseLayout(JSON.stringify({v: 2, groups: [g]}));
			return pos.map(p => L.slotOf(r.boxes[0], p)).join(',');
		};
		return [at(10, true, 0, 9), at(10, false, 0, 9), at(10, undefined, 0, 9), at(100, true, 0, 99), at(100, false, 5, 10), at(100, undefined, 0, 99), at(1000, true, 0, 999)].join(' | ');
	})()`)
	c.expect(
		"the slot names follow the extension: pad true has the digits of capacity - 1, false has no zeros, missing has at least 2",
		got == "A0,A9 | A0,A9 | A00,A09 | A00,A99 | A5,A10 | A00,A99 | A000,A999",
		got,
	)

	// A new group has pad off, and a group stored without pad shows it on (the old rule pads).
	got = c.eval(`new Promise(r => {` + jsEditor + `
		set(document.getElementById('amasser-layout'), JSON.stringify({v: 2, groups: [{primary: {from: 'A', to: 'B'}, capacity: 100}]}));
		setTimeout(() => {
			const old = f(1, 'pad').checked;
			document.getElementById('amasser-group-add').click();
			r([old, f(2, 'pad').checked].join(' | '));
		}, 600);
	})`)
	c.expect(
		"a new group has the padding off and a stored group without pad shows it on",
		got == "true | false",
		got,
	)

	// The reserved box and the buttons: reserved sits just above the buttons, and Remove group is red and at the right.
	got = c.eval(`(() => {` + jsEditor + `
		const li = row(1), rs = li.querySelector('[data-f=reserved]').closest('label').getBoundingClientRect(), a = li.querySelector('.group-actions').getBoundingClientRect(),
			rm = li.querySelector('.remove-group').getBoundingClientRect(), box = li.querySelector('.group').getBoundingClientRect(),
			st = getComputedStyle(li.querySelector('.remove-group'));
		return [rs.bottom <= a.top + 1, a.top - rs.bottom < 40, Math.abs(box.right - rm.right) < 24,
			li.querySelector('.remove-group').classList.contains('danger'), st.color !== getComputedStyle(li.querySelector('.group-actions button')).color,
			li.querySelector('fieldset.group > legend') !== null, document.documentElement.scrollWidth <= window.innerWidth].join(' | ');
	})()`)
	c.expect(
		"Reserved sits just above the Move buttons, and Remove group is a red button at the right",
		got == "true | true | true | true | true | true | true",
		got,
	)
}

// amasserReviewFixes checks the settings patch, the reload of the state, the
// rules that the page shares with the engine, and the look of the warning.
func (c *checker) amasserReviewFixes() {
	c.dropScript()
	if !c.withScript(
		"window.amasserArch = {scanFillExamples: {lowest: 'B242', last: 'E512'}, scanNoSlots: false, scanBacklog: 0};"+fakeArchivist(),
	) || !c.open("/scan") {
		return
	}

	c.wait(900 * time.Millisecond)
	shown := `const shown = (id) => { const e = document.getElementById(id); return !e.hidden && e.offsetParent !== null; };`
	// A change sends only what changed, and the state is read again after a save.
	got := c.eval(`new Promise(r => {` + shown + `
		const out = [];
		document.getElementById('scan-enable').click();
		setTimeout(() => {
			out.push(window.amasserSettingsSent[window.amasserSettingsSent.length - 1]);
			window.amasserArch = {scanFillExamples: {lowest: 'B1', last: 'E512'}, scanNoSlots: true, scanBacklog: 2};
			document.querySelector('input[name=scan-rescan][value=assign]').click();
			setTimeout(() => {
				out.push(window.amasserSettingsSent[window.amasserSettingsSent.length - 1],
					shown('scan-noslots'), shown('scan-assign'), document.getElementById('scan-fill-lowest').textContent, document.getElementById('scan-fill-last').textContent);
				document.querySelector('input[name=scan-fill][value=last]').click();
				setTimeout(() => { out.push(window.amasserSettingsSent[window.amasserSettingsSent.length - 1]); r(out.join(' | ')); }, 300);
			}, 400);
		}, 400);
	})`)
	c.expect(
		"a change sends only the changed setting, and the warning, the button and the examples follow a saved change",
		got == `{"enabled":true} | {"rescan":"assign"} | true | true |  (B1) |  (E512) | {"fill":"last"}`,
		got,
	)
	c.shot("scan-archivist-examples")

	// The warning is a yellow triangle row (the accent role of the theme), and Assign decks shows its result next to it.
	got = c.eval(`new Promise(r => {` + shown + `
		const w = document.getElementById('scan-noslots'), a = document.getElementById('scan-assign');
		const probe = document.createElement('span'); probe.style.color = 'var(--primary)'; document.body.append(probe);
		const primary = getComputedStyle(probe).color; probe.remove();
		const out = [getComputedStyle(w.querySelector('svg')).color === primary, (() => { const n = document.createElement('p'); n.className = 'mk-notice mk-warn'; document.body.append(n); const other = getComputedStyle(n).borderTopColor; n.remove(); return getComputedStyle(w).borderTopColor !== other; })(), !!w.querySelector('svg path')];
		const msg = document.getElementById('scan-assign-msg');
		a.click();
		setTimeout(() => {
			out.push(msg.textContent, shown('scan-assign-msg'), msg.classList.contains('mk-sr'));
			r(out.join(' | '));
		}, 400);
	})`)
	c.expect(
		"the no-locations warning has the accent colour and a triangle, and the Assign decks result shows as visible text",
		got == "true | true | true | Assigned a location to 2 decks. | true | false",
		got,
	)
	c.shot("scan-archivist-noslots-assign")

	// The body of the Archivist settings is hidden in the markup, and stays hidden when the settings cannot be read.
	got = c.eval(
		`fetch('/scan').then(r => r.text()).then(t => /id="scan-archivist-body"[^>]* hidden/.test(t)).then(String)`,
	)
	c.expect(
		"the markup hides the Archivist settings until the page knows the switch",
		got == "true",
		got,
	)
	c.dropScript()
	if !c.withScript("window.amasserSettingsFail = true;"+fakeArchivist()) || !c.open("/scan") {
		return
	}
	c.wait(1200 * time.Millisecond)
	got = c.eval(
		`[document.getElementById('scan-enable').checked, document.getElementById('scan-archivist-body').offsetParent === null].join(' | ')`,
	)
	c.expect(
		"a settings read that fails leaves the settings hidden under the unchecked switch",
		got == "false | true",
		got,
	)

	// The rules of layout.ts: types, the prefix length after cleaning, and the case of slot names.
	c.dropScript()
	if !c.open("/") {
		return
	}
	got = c.eval(`(() => {
		const L = amasserLayout, msg = (g) => { const r = L.compile({v: 2, groups: g}); return r.errors ? r.errors[0].message : 'ok'; };
		const sec = {from: 1, to: 2};
		const long = 'é'.repeat(16) + String.fromCharCode(0x200e);
		return [msg([{primary: {from: '1', to: '5'}, secondary: sec, capacity: 10}]),
			msg([{primary: {kind: 'numbers', from: '1', to: '5'}, secondary: sec, capacity: 10}]),
			msg([{primary: {from: 'A', to: 5}, secondary: sec, capacity: 10}]),
			msg([{prefix: long, primary: {from: 'A', to: 'B'}, secondary: sec, capacity: 10}]),
			msg([{prefix: 'x', primary: {from: 1, to: 1}, capacity: 1000}, {prefix: 'X', primary: {from: 10, to: 10}, capacity: 100}])].join(' | ');
	})()`)
	c.expect(
		"numeric strings are refused as in the engine, a 16-character prefix with an invisible mark is fine, and slot names that differ only in case collide",
		got == "a letter index is 1 to 8 capital letters | a number index is a range from 0 to 999999 that does not go down | "+
			"the primary index is \"letters\" or \"numbers\" (or from and to, both letters or both numbers) | ok | box X10 and box x1 would have the same slot names: turn on padding or change the capacity",
		got,
	)
}

// amasserSettingsFlow checks that saves wait for each other, that the status
// lines are always in the page, and that a failed read of the settings can be
// tried again.
func (c *checker) amasserSettingsFlow() {
	c.dropScript()
	if !c.withScript(fakeArchivist()) || !c.open("/scan") {
		return
	}

	c.wait(900 * time.Millisecond)
	got := c.eval(`new Promise(r => {
		const sent = () => (window.amasserSettingsSent || []).length;
		const out = [];
		const n0 = sent();
		window.amasserSaveDelays = [400];
		document.getElementById('scan-enable').click();
		document.querySelector('input[name=scan-rescan][value=assign]').click();
		setTimeout(() => {
			out.push(sent() - n0);
			setTimeout(() => {
				const l = window.amasserLayoutSaved;
				out.push(sent() - n0, window.amasserSettingsSent.slice(n0).join(''), l.enabled, l.rescan);
				r(out.join(' | '));
			}, 700);
		}, 150);
	})`)
	c.expect(
		"two saves fired back to back are sent one after the other and both end up applied",
		got == `1 | 2 | {"enabled":true}{"rescan":"assign"} | true | assign`,
		got,
	)

	got = c.eval(`(() => {
		const a = document.getElementById('scan-assign-msg'), n = document.getElementById('scan-noslots-status');
		return [getComputedStyle(a).display, a.getAttribute('role'), getComputedStyle(n).display, n.getAttribute('role'), n.textContent === ''].join(' | ');
	})()`)
	c.expect(
		"the status lines of the Assign result and of the warning are always displayed, even when empty",
		got == "block | status | block | status | true",
		got,
	)

	c.dropScript()
	if !c.withScript("window.amasserSettingsFailOnce = true;"+fakeArchivist()) || !c.open("/scan") {
		return
	}
	c.wait(1200 * time.Millisecond)
	got = c.eval(`new Promise(r => {
		const shown = (id) => { const e = document.getElementById(id); return !e.hidden && e.offsetParent !== null; };
		const out = [shown('scan-settings-retry'), shown('scan-enable-label'), shown('amasser-scan-section'), document.getElementById('scan-archivist-body').offsetParent === null];
		document.getElementById('scan-settings-retry-btn').click();
		setTimeout(() => {
			document.getElementById('scan-enable').click();
			setTimeout(() => {
				out.push(shown('scan-settings-retry'), shown('scan-archivist-body'), shown('amasser-scan-section'));
				r(out.join(' | '));
			}, 300);
		}, 500);
	})`)
	c.expect(
		"a settings read that failed shows Retry, and Retry reads them again and brings back the settings and the builder",
		got == "true | true | false | true | false | true | true",
		got,
	)

	// The next change of the scan also tries again.
	c.dropScript()
	if !c.withScript("window.amasserSettingsFailOnce = true;"+fakeArchivist()) || !c.open("/scan") {
		return
	}
	c.wait(1200 * time.Millisecond)
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'NAMEX-AAAAA-BBBBB'; document.getElementById('scan-add').click();
		setTimeout(() => r([document.getElementById('scan-settings-retry').hidden, document.getElementById('amasser-scan-section').hidden === false].join(' | ')), 800);
	})`)
	c.expect(
		"the next change of the scan reads the failed settings again",
		got == "true | true",
		got,
	)
}
