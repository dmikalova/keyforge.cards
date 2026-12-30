package main

import (
	"strings"
	"time"
)

// scanHandler is the part of the fake extension that answers the scan
// messages of Amasser 2.5. It keeps the queue in memory, answers with the
// shape of the real engine (an item has no code), and records each request
// that the page sends to the network, so that the check can show that no
// code goes to a keyforge.cards URL.
const scanHandler = `
		const t = d.request.type;
		if (t.startsWith('SCAN') || t.startsWith('CLONE')) {
			const reply = (r) => postMessage({source: 'amasser-ext', id: d.id, result: r}, location.origin);
			const push = () => postMessage({source: 'amasser-ext', type: 'SCAN_CHANGED',
				status: {left: q.filter(i => i.status === 'queued').length, etaMs: 0, banner: ''}}, location.origin);
			if (t === 'SCAN') {
				const o = d.request.opts;
				const clone = /c-/i.test(d.request.text);
				const n = ++seq;
				const item = {id: String(n), hash: 'h' + n, status: 'queued', slot: o.fileAway ? 'B1' + String(n - 1).padStart(2, '0') : null,
					deckId: null, message: ''};
				q.push({...item});
				if (clone) clones.push({copyId: 'h' + n + 'copy', slot: item.slot, status: 'clone'});
				window.amasserOpts.push(o);
				reply(item);
				setTimeout(() => { q[q.length - 1].status = clone ? 'clone' : 'owned'; push(); }, 50);
			} else if (t === 'SCAN_QUEUE') reply(q);
			else if (t === 'SCAN_STATUS') reply({left: q.filter(i => i.status === 'queued').length, etaMs: 0, banner: q.length > 3 ? 'Master Vault is slow: waiting 10 s' : ''});
			else if (t === 'SCAN_SETTINGS') { if (d.request.settings) { layout = d.request.settings; window.amasserLayoutSaved = layout; } reply(layout); }
			else if (t === 'CLONES_UNLINKED') reply(clones);
			else if (t === 'CLONE_LINK') { window.amasserLinked = d.request; clones = clones.filter(c => c.copyId !== d.request.copyId); reply({ok: true}); push(); }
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
	let q = [], clones = [{copyId: 'h3copy', slot: 'B102', status: 'clone'}], seq = 0;
	let layout = {layout: 'A1 60 reserved\nB1-B2 100\n', fillGaps: false};
`

// fakeScan is the fake extension with the capability "scan".
func fakeScan() string {
	s := strings.Replace(
		fakeAmasser,
		"dataset.amasser = '2.0.0'",
		"dataset.amasser = '2.5.0', document.documentElement.dataset.amasserCapabilities = 'scan locations'",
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
	}

	// Without the capability, the new options stay hidden.
	if c.withScript(fakeAmasser) {
		if c.open("/sync") {
			got := c.eval(`new Promise(r => setTimeout(() => r([
				document.getElementById('amasser-scan-section').hidden,
				document.getElementById('amasser-clones-section').hidden,
				window.amasserSent.filter(t => t.startsWith('SCAN') || t.startsWith('CLONE')).length,
			].join(' ')), 1500))`)
			c.expect(
				"an extension without scan shows no scan options on the sync page",
				got == "true true 0",
				got,
			)
		}

		if c.open("/scan") {
			got := c.eval(`new Promise(r => setTimeout(() => r([
				document.getElementById('scan-app').hidden,
				document.getElementById('scan-missing').textContent.includes('Amasser 2.5'),
				window.amasserSent.filter(t => t.startsWith('SCAN')).length,
				document.querySelector('meta[name=robots]')?.content,
			].join(' ')), 2200))`)
			c.expect(
				"an old extension gets the update notice on the scan page",
				strings.HasPrefix(got, "true true 0"),
				got,
			)
		}

		c.dropScript()
	}

	if c.open("/scan") {
		c.wait(2500 * time.Millisecond)
		got := c.eval(
			`[document.getElementById('scan-app').hidden, document.getElementById('scan-missing').hidden,
			document.getElementById('scan-missing').textContent.includes('needs the Amasser extension')].join(' ')`,
		)
		c.expect(
			"the scan page without the extension says how to get Amasser",
			got == "true false true",
			got,
		)
		c.shot("scan-off")
	}

	if !c.withScript(fakeScan()) {
		return
	}

	defer c.dropScript()

	if !c.open("/scan") {
		return
	}

	c.wait(800 * time.Millisecond)
	got := c.eval(`[document.getElementById('scan-app').hidden,
		document.getElementById('scan-video').hidden,
		document.getElementById('scan-camera-stop').hidden,
		[...document.querySelectorAll('#scan-box option')].map(o => o.value).join(',')].join(' ')`)
	c.expect(
		"the scan page shows with the capability, the camera is off, reserved boxes are listed",
		got == "false true true ,A1",
		got,
	)

	// Type a code and press Enter.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'AAAAA-BBBBB-CCCCC';
		f.form.requestSubmit();
		setTimeout(() => r([f.value === '' ? 'cleared' : 'kept',
			document.getElementById('scan-slot').textContent,
			[...document.querySelectorAll('#scan-queue li')].map(li => li.querySelector('.slot').textContent + ':' + li.querySelector('.state').textContent).join(','),
			JSON.stringify(window.amasserOpts[0])].join(' | ')), 600);
	})`)
	c.expect("typing a code and Enter queues it, clears the field and shows the slot big",
		got == `cleared | → B100 | B100:Registered | {"mode":"add","fileAway":true}`, got)

	// Options: refile mode, file away off, a reserved box.
	got = c.eval(`new Promise(r => {
		document.querySelector('input[name=scan-mode][value=refile]').click();
		document.getElementById('scan-file').click();
		document.getElementById('scan-box').value = 'A1';
		const f = document.getElementById('scan-code');
		f.value = 'DDDDD-EEEEE-FFFFF';
		f.form.requestSubmit();
		setTimeout(() => r(JSON.stringify(window.amasserOpts[1])), 400);
	})`)
	c.expect(
		"the options go with the scan",
		got == `{"mode":"refile","fileAway":false,"reservedBox":"A1"}`,
		got,
	)

	// A clone asks for its original.
	got = c.eval(`new Promise(r => {
		const f = document.getElementById('scan-code');
		f.value = 'C-GGGGG-HHHHH-IIIII';
		f.form.requestSubmit();
		setTimeout(() => {
			const open = document.getElementById('scan-clone-dialog').open;
			document.getElementById('scan-clone-code').value = 'JJJJJ-KKKKK-LLLLL';
			document.getElementById('scan-clone-link').click();
			setTimeout(() => r([open, JSON.stringify(window.amasserLinked && window.amasserLinked.to),
				window.amasserLinked && window.amasserLinked.type].join(' | ')), 400);
		}, 400);
	})`)
	c.expect("a clone code asks for the original, and linking sends the original", got ==
		`true | {"code":"JJJJJ-KKKKK-LLLLL"} | CLONE_LINK`, got)
	c.shot("scan")

	// No code in any request of the page, and no code on the page after the scan.
	got = c.eval(`(() => {
		const all = window.amasserNet.join('\n') + '\n' + performance.getEntriesByType('resource').map(e => e.name).join('\n');
		const text = document.body.innerText + document.documentElement.outerHTML.replace(/<script[\s\S]*?<\/script>/g, '');
		const codes = ['AAAAA-BBBBB-CCCCC', 'DDDDD-EEEEE-FFFFF', 'GGGGG-HHHHH-IIIII', 'JJJJJ-KKKKK-LLLLL'];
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

	// The sync page: the layout setting with a live preview, and the clones.
	if !c.open("/sync") {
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

	got = c.eval(`[document.getElementById('amasser-clones-section').hidden,
		[...document.querySelectorAll('#amasser-clones li')].map(li => li.querySelector('.slot').textContent + ':' +
			[...li.querySelectorAll('button')].map(b => b.textContent).join('+')).join(',')].join(' | ')`)
	c.expect(
		"the sync page lists the clones without a deck, with Link and Refile",
		got == "false | B102:Link+Refile",
		got,
	)

	got = c.eval(`new Promise(r => {
		const li = document.querySelector('#amasser-clones li');
		li.querySelector('input').value = 'MMMMM-NNNNN-OOOOO';
		li.querySelector('button').click();
		setTimeout(() => r([window.amasserLinked.copyId, JSON.stringify(window.amasserLinked.to),
			document.getElementById('amasser-clones-section').hidden].join(' | ')), 500);
	})`)
	c.expect("Link sends the clone and the original, and the clone leaves the list", got ==
		`h3copy | {"code":"MMMMM-NNNNN-OOOOO"} | true`, got)
	c.shot("sync-boxes")

	if c.w.mobile {
		over := c.eval(`String(document.documentElement.scrollWidth > window.innerWidth)`)
		c.expect("the sync page has no horizontal scroll with the layout", over == "false", over)
	}
}
