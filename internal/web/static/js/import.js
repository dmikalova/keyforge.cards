// The import page of Amasser (/import): the locations of The Archivist, from its
// CSV export. The file is read here, in the browser, and goes only to the
// extension (IMPORT_ARCHIVIST_*). The page never sends it to a server, keeps
// nothing, and shows only what the extension answers: the rows of the preview,
// the counts and the skipped decks. All text goes in with textContent.
(() => {
  "use strict";

  const bridge = globalThis.amasserBridge;
  const app = document.getElementById("import-app");
  if (!bridge || !app) {
    return;
  }
  const { ask, found, capabilities } = bridge;
  const $ = (id) => document.getElementById(id);

  const MAX_BYTES = 5 * 1024 * 1024;
  const POLL_MS = 2000;
  const DEBOUNCE_MS = 300;

  const el = (tag, props, ...kids) => {
    const n = document.createElement(tag);
    Object.assign(n, props);
    n.append(...kids);
    return n;
  };
  const setText = (node, text) => {
    if (node.textContent !== text) {
      node.textContent = text;
    }
  };
  const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

  // The text of the file, kept only until the import starts.
  let text = null;
  let previewSeq = 0;
  let debounce = 0;
  let running = false;
  let pollTimer = 0;

  const fileInput = $("import-file");
  const sep = $("import-sep");
  const start = $("import-start");
  const errorBox = $("import-error");

  const showError = (message) => {
    setText(errorBox, message);
    errorBox.hidden = !message;
  };
  const clearPreview = () => {
    $("import-preview").hidden = true;
    start.disabled = true;
  };

  // ---- the preview ----

  const renderPreview = (p) => {
    setText($("import-notice"), String(p.notice || ""));
    // The notice is the warning of the extension. The overwrite is said here
    // too, in case an extension leaves it out.
    const warn =
      "This replaces the Location text of every deck in the file, including text you typed yourself.";
    if (p.overwrites !== false && !String(p.notice || "").includes("replaces")) {
      setText($("import-notice"), [warn, p.notice].filter(Boolean).join(" "));
    }
    const parts = [
      plural(Number(p.rows) || 0, "row", "rows"),
      plural(Number(p.decks) || 0, "deck", "decks"),
    ];
    if (Number(p.clones) > 0) {
      parts.push(plural(Number(p.clones), "clone", "clones"));
    }
    if (Number(p.byCode) > 0) {
      parts.push(`${Number(p.byCode)} found by code`);
    }
    if (Number(p.unusable) > 0) {
      parts.push(`${Number(p.unusable)} skipped (no usable deck)`);
    }
    setText($("import-counts"), parts.join(" · "));
    const rows = (p.first || [])
      .slice(0, 5)
      .map((r) =>
        el(
          "tr",
          {},
          el("td", { textContent: String(r.label ?? "") }),
          el("td", { textContent: String(r.position ?? "") }),
          el("td", { textContent: String(r.deckName ?? "") }),
          el("td", { textContent: String(r.location ?? "") }),
        ),
      );
    $("import-rows").replaceChildren(...rows);
    $("import-preview").hidden = false;
    start.disabled = running;
  };

  const preview = async () => {
    if (text === null) {
      return;
    }
    const n = ++previewSeq;
    let r;
    try {
      r = await ask({ type: "IMPORT_ARCHIVIST_PARSE", text, separator: sep.value });
    } catch (err) {
      if (n === previewSeq) {
        clearPreview();
        showError(String((err && err.message) || err));
      }
      return;
    }
    // An answer to an older ask (another separator) is not the preview any more.
    if (n !== previewSeq) {
      return;
    }
    if (!r || r.ok !== true) {
      clearPreview();
      const e = (r && r.error) || {};
      showError(
        e.line
          ? `Line ${e.line}: ${e.message || "this line cannot be read"}`
          : String(e.message || "The file cannot be read."),
      );
      return;
    }
    showError("");
    renderPreview(r.preview || {});
  };

  fileInput.addEventListener("change", async () => {
    previewSeq++;
    text = null;
    clearPreview();
    showError("");
    const file = fileInput.files && fileInput.files[0];
    if (!file) {
      return;
    }
    if (file.size > MAX_BYTES) {
      fileInput.value = "";
      showError("The file is over 5 MB. Export fewer scans, or split the file.");
      return;
    }
    try {
      text = await file.text();
    } catch {
      showError("The file cannot be read.");
      return;
    }
    preview();
  });

  // A new separator asks for the preview again, when the typing has stopped.
  sep.addEventListener("change", () => {
    clearTimeout(debounce);
    previewSeq++;
    start.disabled = true;
    debounce = setTimeout(preview, DEBOUNCE_MS);
  });

  // ---- the job ----

  const setRunning = (on) => {
    running = on;
    fileInput.disabled = on;
    sep.disabled = on;
    start.disabled = on || $("import-preview").hidden;
  };

  const renderStatus = (s) => {
    const state = s.state || "none";
    const panel = $("import-progress");
    if (state === "none") {
      panel.hidden = true;
      setRunning(false);
      return;
    }
    panel.hidden = false;
    const total = Number(s.total) || 0;
    const applied = Number(s.applied) || 0;
    const skipped = Number(s.skipped) || 0;
    const bar = $("import-bar");
    bar.max = Math.max(total, 1);
    bar.value = state === "done" ? bar.max : Math.min(applied + skipped, bar.max);
    let line;
    if (state === "running") {
      line = `Importing: ${applied} of ${total} decks updated`;
      if (skipped > 0) {
        line += `, ${skipped} skipped`;
      }
      line += ".";
    } else if (state === "done") {
      line =
        `Done. ${applied} of ${total} decks updated` +
        (skipped > 0 ? `, ${skipped} skipped.` : ".");
    } else if (state === "cancelled") {
      line = `Cancelled. ${applied} decks were updated before it stopped.`;
    } else if (state === "needs-newer") {
      line = "Decks needs a newer version to take this import. Amasser tries again when it starts.";
    } else {
      line = "The import stopped.";
    }
    if (s.message && state !== "running") {
      line += " " + String(s.message);
    }
    setText($("import-state"), line);
    $("import-cancel").hidden = state !== "running";
    // The skipped decks: name, location and reason, never a code.
    const list = Array.isArray(s.skippedList) ? s.skippedList : [];
    $("import-skipped").hidden = list.length === 0;
    if (list.length > 0) {
      setText($("import-skipped-summary"), `Skipped decks (${list.length})`);
      $("import-skipped-rows").replaceChildren(
        ...list.map((r) =>
          el(
            "tr",
            {},
            el("td", { textContent: String(r.name ?? "") }),
            el("td", { textContent: String(r.location ?? "") }),
            el("td", { textContent: String(r.reason ?? "") }),
          ),
        ),
      );
    }
    setRunning(state === "running");
    if (state === "running") {
      schedule();
    }
  };

  // Polls every 2 s while the job runs and the tab shows. A hidden tab looks
  // again when it comes back. A job that is not running is not polled.
  const poll = async () => {
    pollTimer = 0;
    if (!running || document.hidden) {
      return;
    }
    try {
      renderStatus(await ask({ type: "IMPORT_ARCHIVIST_STATUS" }));
    } catch {
      schedule();
    }
  };
  const schedule = () => {
    if (!pollTimer && running && !document.hidden) {
      pollTimer = setTimeout(poll, POLL_MS);
    }
  };
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && running && !pollTimer) {
      poll();
    }
  });

  start.addEventListener("click", async () => {
    if (text === null || start.disabled) {
      return;
    }
    start.disabled = true;
    let r;
    try {
      r = await ask({ type: "IMPORT_ARCHIVIST_START", text, separator: sep.value });
    } catch (err) {
      start.disabled = false;
      showError(String((err && err.message) || err));
      return;
    }
    if (!r || r.ok !== true) {
      start.disabled = false;
      const e = (r && r.error) || {};
      showError(
        e.line
          ? `Line ${e.line}: ${e.message || "this line cannot be read"}`
          : String(e.message || "The import did not start."),
      );
      return;
    }
    // The extension has the file now: the page lets go of it.
    text = null;
    fileInput.value = "";
    showError("");
    $("import-preview").hidden = true;
    renderStatus(r.status || { state: "running", total: 0, applied: 0 });
    $("import-h-progress").focus();
  });

  $("import-cancel").addEventListener("click", async () => {
    try {
      renderStatus(await ask({ type: "IMPORT_ARCHIVIST_CANCEL" }));
    } catch (err) {
      showError(String((err && err.message) || err));
    }
    // The form is free again: the next step is a file.
    fileInput.focus();
  });

  // ---- the start of the page ----

  Promise.all([found, capabilities]).then(([version, caps]) => {
    const missing = $("import-missing");
    if (!caps.includes("import-archivist")) {
      const message = version
        ? "Importing needs a newer Amasser. Your browser updates extensions on its own within a day."
        : "Importing needs the Amasser extension.";
      missing.replaceChildren(
        el("p", { textContent: message }),
        el("a", { href: "/", className: "button", textContent: "Get Amasser" }),
      );
      return;
    }
    missing.hidden = true;
    app.hidden = false;
    // A job that runs from before shows its progress.
    ask({ type: "IMPORT_ARCHIVIST_STATUS" }).then(
      (s) => {
        if (s && s.state && s.state !== "none") {
          renderStatus(s);
        }
      },
      () => {},
    );
  });
})();
