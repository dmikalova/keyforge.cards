package main

import (
	"encoding/json"
	"strings"
	"time"
)

// importHandler is the part of the fake extension that answers the import
// messages of The Archivist. It keeps the file out of the answers, as the
// extension does: a preview has labels, positions, names and locations only.
const importHandler = `
		if (d.request.type.startsWith('IMPORT_ARCHIVIST')) {
			const t = d.request.type;
			const reply = (r, ms) => setTimeout(() => postMessage({source: 'amasser-ext', id: d.id, result: r}, location.origin), ms || 0);
			const text = d.request.text || '';
			const join = {none: '', space: ' ', dash: '-'}[d.request.separator || 'space'];
			(window.amasserImportCalls ||= []).push(t + ':' + (d.request.separator || '') + ':' + (d.request.text === undefined ? '' : 'file'));
			const job = (window.amasserJob ||= {state: 'none', total: 0, applied: 0, pending: 0, skipped: 0, skippedList: [], message: ''});
			if (t === 'IMPORT_ARCHIVIST_PARSE' || t === 'IMPORT_ARCHIVIST_START') {
				if (/BADFILE/.test(text)) { reply({ok: false, error: {line: 3, message: 'the column deck_name is missing'}}); return; }
				const rows = text.split('\n').filter(Boolean).slice(1).map(l => l.split(','));
				if (t === 'IMPORT_ARCHIVIST_PARSE') {
					const first = rows.slice(0, 5).map(c => ({label: c[0], position: c[1], deckName: c[2], location: c[0] + join + c[1]}));
					reply({ok: true, preview: {rows: rows.length, decks: rows.length - 1, clones: 1, byCode: 2, unusable: 1, first, overwrites: true,
						notice: 'This replaces the Location text of every deck in the file, including text you typed yourself.'}},
						d.request.separator === 'none' && window.amasserSlowNone ? 600 : 0);
					return;
				}
				Object.assign(job, {state: /NEWER/.test(text) ? 'needs-newer' : /ERRJOB/.test(text) ? 'error' : 'running', total: /KEEPGOING/.test(text) ? 100 : 4,
					applied: 0, pending: 4, skipped: 0, skippedList: [], message: /ERRJOB/.test(text) ? 'boom' : '', skip: /SKIPME/.test(text)});
				window.amasserPolls = 0;
				reply({ok: true, status: {...job}});
				return;
			}
			if (t === 'IMPORT_ARCHIVIST_STATUS') {
				if (job.state === 'running') {
					window.amasserPolls++;
					job.applied += job.total === 100 ? 1 : 2;
					if (job.applied >= job.total) {
						job.state = 'done';
						if (job.skip) { job.applied = job.total - 1; job.skipped = 1; job.skippedList = [{name: '<i>Odd Deck</i>', location: 'A1 9', reason: 'not in your collection'}]; }
					}
				}
				reply({...job});
				return;
			}
			if (t === 'IMPORT_ARCHIVIST_CANCEL') {
				if (job.state === 'running') job.state = 'cancelled';
				reply({...job});
				return;
			}
		}
`

// fakeImport is the fake extension with the import capability.
func fakeImport() string {
	s := strings.Replace(
		fakeScan(),
		"scan-account locations",
		"scan-account locations import-archivist",
		1,
	)

	return strings.Replace(
		s,
		"window.amasserSent.push(d.request.type);",
		"window.amasserSent.push(d.request.type);"+importHandler,
		1,
	)
}

// csvOf makes a CSV text of the export of The Archivist, with a code in each
// row that must never reach the page.
func csvOf(extra string, rows int) string {
	var b strings.Builder

	b.WriteString("label,position,deck_name,deck_code\n")

	for i := 1; i <= rows; i++ {
		b.WriteString(
			"A1," + string(
				rune('0'+i%10),
			) + ",Deck " + string(
				rune('0'+i%10),
			) + ",SECRETCODE-" + string(
				rune('0'+i%10),
			) + "\n",
		)
	}

	return b.String() + extra
}

func jsString(s string) string {
	b, _ := json.Marshal(s)

	return string(b)
}

// pickFile puts a file in the file input and sends the change event.
func pickFile(text string) string {
	return `(() => { const dt = new DataTransfer(); dt.items.add(new File([` + jsString(
		text,
	) + `], 'scans.csv', {type: 'text/csv'}));
		const i = document.getElementById('import-file'); i.files = dt.files; i.dispatchEvent(new Event('change', {bubbles: true})); })()`
}

// amasserImport checks the import page of The Archivist.
func (c *checker) amasserImport() {
	c.dropScript()

	// Without the capability the page says how to get a newer Amasser, and sends nothing.
	if !c.withScript(fakeScan()) || !c.open("/import") {
		return
	}

	c.wait(800 * time.Millisecond)
	got := c.eval(
		`[document.getElementById('import-app').hidden, document.getElementById('import-missing').textContent,
		document.querySelector('#import-missing a.button') !== null, window.amasserSent.filter(t => t.startsWith('IMPORT')).length,
		getComputedStyle(document.querySelector('#import-missing a.button')).display !== 'none'].join(' | ')`,
	)
	c.expect(
		"without the capability the import page asks for a newer Amasser",
		got == "true | Importing needs a newer Amasser. Your browser updates extensions on its own within a day.Get Amasser | true | 0 | true",
		got,
	)
	c.shot("import-missing")

	c.dropScript()

	if !c.withScript(fakeImport()) || !c.open("/import") {
		return
	}

	c.wait(800 * time.Millisecond)
	got = c.eval(`(() => {
		const a = document.querySelector('#import-app a[href="https://jtrussell.me/the-archivist/"]');
		return [document.getElementById('import-app').hidden, document.getElementById('import-missing').hidden,
			[...document.querySelectorAll('.amasser-nav a')].map(x => x.textContent + ':' + (x.getAttribute('aria-current') || '-')).join(','),
			document.querySelector('meta[name=robots]')?.content.includes('noindex'), !!a && a.rel.includes('noopener'),
			document.getElementById('import-app').textContent.includes('Export All Scans (CSV)') && document.getElementById('import-app').textContent.includes('jtrussell'),
			document.getElementById('import-start').disabled, document.getElementById('import-preview').hidden,
			[...document.querySelectorAll('#import-sep option')].map(o => o.value).join(','),
			document.getElementById('import-file').accept].join(' | ');
	})()`)
	c.expect(
		"the import page credits The Archivist, marks Import, and starts with nothing to start",
		got == "false | true | Sync:-,Scan:-,Import:page | true | true | true | true | true | space,dash,none | .csv,text/csv",
		got,
	)

	// A file: the preview has the counts, the notice, five rows, and the start button works.
	good := csvOf("", 7)
	c.eval(pickFile(good))
	c.wait(700 * time.Millisecond)
	got = c.eval(`(() => {
		const rows = [...document.querySelectorAll('#import-rows tr')].map(r => [...r.children].map(td => td.textContent).join('/'));
		return [document.getElementById('import-preview').hidden, rows.length, rows[0], document.getElementById('import-counts').textContent,
			document.getElementById('import-notice').textContent, document.getElementById('import-start').disabled,
			document.body.innerText.includes('SECRETCODE')].join(' | ');
	})()`)
	c.expect(
		"a file gives a preview of five rows with counts and the overwrite notice, and no code on the page",
		got == "false | 5 | A1/1/Deck 1/A1 1 | 7 rows · 6 decks · 1 clone · 2 found by code · 1 skipped (no usable deck) | "+
			"This replaces the Location text of every deck in the file, including text you typed yourself. | false | false",
		got,
	)
	c.shot("import-preview")

	// The separator asks again, once for quick changes, and an older answer does not replace a newer one.
	got = c.eval(`new Promise(r => {
		const sep = document.getElementById('import-sep');
		const first = () => document.querySelector('#import-rows tr td:last-child').textContent;
		window.amasserImportCalls.length = 0;
		sep.value = 'none'; sep.dispatchEvent(new Event('change'));
		sep.value = 'dash'; sep.dispatchEvent(new Event('change'));
		const disabled = document.getElementById('import-start').disabled;
		setTimeout(() => r([disabled, first(), window.amasserImportCalls.join(','), document.getElementById('import-start').disabled].join(' | ')), 800);
	})`)
	c.expect("a change of the separator asks once after the typing, and the preview follows it",
		got == "true | A1-1 | IMPORT_ARCHIVIST_PARSE:dash:file | false", got)

	got = c.eval(`new Promise(r => {
		const sep = document.getElementById('import-sep');
		window.amasserSlowNone = true;
		sep.value = 'none'; sep.dispatchEvent(new Event('change'));
		setTimeout(() => { sep.value = 'space'; sep.dispatchEvent(new Event('change')); }, 400);
		setTimeout(() => { window.amasserSlowNone = false; r(document.querySelector('#import-rows tr td:last-child').textContent); }, 1800);
	})`)
	c.expect(
		"an older preview answer does not replace the preview of the separator now chosen",
		got == "A1 1",
		got,
	)

	// A bad file: the line, no preview, no start.
	c.eval(pickFile(csvOf("BADFILE\n", 2)))
	c.wait(500 * time.Millisecond)
	got = c.eval(
		`[document.getElementById('import-error').textContent, document.getElementById('import-error').getAttribute('role'),
		document.getElementById('import-preview').hidden, document.getElementById('import-start').disabled].join(' | ')`,
	)
	c.expect("a bad file shows its line and the reason, and no preview and no start",
		got == "Line 3: the column deck_name is missing | alert | true | true", got)
	c.shot("import-error")

	// A file over 5 MB is refused here, and never sent.
	got = c.eval(`new Promise(r => {
		window.amasserImportCalls.length = 0;
		const dt = new DataTransfer(); dt.items.add(new File([new Uint8Array(5 * 1024 * 1024 + 1)], 'big.csv'));
		const i = document.getElementById('import-file'); i.files = dt.files; i.dispatchEvent(new Event('change', {bubbles: true}));
		setTimeout(() => r([document.getElementById('import-error').textContent, i.value === '', window.amasserImportCalls.length,
			document.getElementById('import-start').disabled].join(' | ')), 500);
	})`)
	c.expect(
		"a file over 5 MB is refused in the page and not sent",
		got == "The file is over 5 MB. Export fewer scans, or split the file. | true | 0 | true",
		got,
	)

	// Start: progress, polling, and the end. Polls stop when the job is done.
	c.eval(pickFile(csvOf("", 3)))
	c.wait(600 * time.Millisecond)
	c.eval(`document.getElementById('import-start').click()`)
	c.wait(400 * time.Millisecond)
	got = c.eval(
		`[document.getElementById('import-progress').hidden, document.getElementById('import-state').textContent,
		document.getElementById('import-file').disabled, document.getElementById('import-sep').disabled, document.getElementById('import-start').disabled,
		document.getElementById('import-preview').hidden, document.activeElement.id, document.getElementById('import-cancel').hidden].join(' | ')`,
	)
	c.expect(
		"a start shows the progress, locks the form and moves the focus to the progress",
		got == "false | Importing: 0 of 4 decks updated. | true | true | true | true | import-h-progress | false",
		got,
	)
	c.shot("import-running")
	c.wait(4800 * time.Millisecond)
	got = c.eval(
		`[document.getElementById('import-state').textContent, document.getElementById('import-cancel').hidden, window.amasserPolls,
		document.getElementById('import-bar').value + '/' + document.getElementById('import-bar').max, document.getElementById('import-file').disabled].join(' | ')`,
	)
	c.wait(2500 * time.Millisecond)
	after := c.eval(`String(window.amasserPolls)`)
	c.expect(
		"the progress polls every 2 s until done, then stops",
		got == "Done. 4 of 4 decks updated. | true | 2 | 4/4 | false" && after == "2",
		got+" / "+after,
	)

	// Skipped decks: a collapsible table with text only.
	c.eval(pickFile(csvOf("SKIPME\n", 2)))
	c.wait(600 * time.Millisecond)
	c.eval(`document.getElementById('import-start').click()`)
	c.wait(4800 * time.Millisecond)
	got = c.eval(
		`[document.getElementById('import-state').textContent, document.getElementById('import-skipped').hidden,
		document.getElementById('import-skipped').open, document.getElementById('import-skipped-summary').textContent,
		[...document.querySelectorAll('#import-skipped-rows td')].map(td => td.textContent).join('/'),
		document.querySelector('#import-skipped-rows i') === null, document.body.innerText.includes('SECRETCODE')].join(' | ')`,
	)
	c.expect(
		"skipped decks show in a closed table with name, location and reason, as text",
		got == "Done. 3 of 4 decks updated, 1 skipped. | false | false | Skipped decks (1) | <i>Odd Deck</i>/A1 9/not in your collection | true | false",
		got,
	)
	c.eval(`document.getElementById('import-skipped').open = true`)
	c.shot("import-done")

	// Cancel, and a hidden tab: no polls while hidden, one when it shows again.
	c.eval(pickFile(csvOf("KEEPGOING\n", 2)))
	c.wait(600 * time.Millisecond)
	c.eval(`document.getElementById('import-start').click()`)
	c.wait(300 * time.Millisecond)
	got = c.eval(`new Promise(r => {
		Object.defineProperty(document, 'hidden', {configurable: true, value: true});
		document.dispatchEvent(new Event('visibilitychange'));
		const p0 = window.amasserPolls;
		setTimeout(() => {
			const hiddenPolls = window.amasserPolls - p0;
			delete document.hidden;
			document.dispatchEvent(new Event('visibilitychange'));
			setTimeout(() => r([hiddenPolls, window.amasserPolls - p0].join(',')), 500);
		}, 2600);
	})`)
	c.expect("no poll while the tab is hidden, and one when it shows again", got == "0,1", got)
	c.eval(`document.getElementById('import-cancel').click()`)
	c.wait(400 * time.Millisecond)
	got = c.eval(
		`new Promise(r => { const p = window.amasserPolls; setTimeout(() => r([document.getElementById('import-state').textContent,
		document.getElementById('import-cancel').hidden, window.amasserPolls - p, document.activeElement.id].join(' | ')), 2600); })`,
	)
	c.expect(
		"Cancel stops the job, shows it and the polling stops",
		strings.HasPrefix(got, "Cancelled. ") &&
			strings.HasSuffix(got, "| true | 0 | import-file"),
		got,
	)

	// A job that needs a newer Decks, and one that stops with an error.
	c.eval(pickFile(csvOf("NEWER\n", 2)))
	c.wait(600 * time.Millisecond)
	c.eval(`document.getElementById('import-start').click()`)
	c.wait(400 * time.Millisecond)
	got = c.eval(`document.getElementById('import-state').textContent`)
	c.expect(
		"a job that needs a newer Decks says so and that Amasser tries again",
		got == "Decks needs a newer version to take this import. Amasser tries again when it starts.",
		got,
	)

	c.eval(pickFile(csvOf("ERRJOB\n", 2)))
	c.wait(600 * time.Millisecond)
	c.eval(`document.getElementById('import-start').click()`)
	c.wait(400 * time.Millisecond)
	got = c.eval(`document.getElementById('import-state').textContent`)
	c.expect(
		"a job that fails says so with the message of the extension",
		got == "The import stopped. boom",
		got,
	)

	if c.w.mobile {
		over := c.eval(`String(document.documentElement.scrollWidth > window.innerWidth)`)
		c.expect("the import page has no horizontal scroll", over == "false", over)
	}

	got = c.eval(
		`[...document.querySelectorAll('#import-app button, #import-app input, #import-app select')]
		.filter(e => e.offsetParent !== null && e.getBoundingClientRect().height < 24).map(e => e.id).join(',')`,
	)
	c.expect("each control of the import page is 24px tall or more", got == "", got)

	got = c.eval(
		`[...document.querySelectorAll('#import-app input, #import-app select')].filter(e => !e.labels || e.labels.length === 0).map(e => e.id).join(',')`,
	)
	c.expect("each field of the import page has a label", got == "", got)

	c.dropScript()
}
