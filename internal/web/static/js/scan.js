// The scan page (/scan), and the box layout and the clone list of the sync
// page (/sync). They show the state of the scan queue that runs in the
// Amasser extension. The page keeps nothing: a deck code goes to the
// extension and never to a keyforge.cards URL, and the answers of the
// extension have no code and no token. The options show only when the
// extension has the capability "scan" (Amasser 2.5 and later).
(() => {
  "use strict";

  const bridge = globalThis.amasserBridge;
  const layoutLib = globalThis.amasserLayout;
  if (!bridge || !layoutLib) {
    return;
  }
  const { ask, capabilities } = bridge;
  const $ = (id) => document.getElementById(id);

  const el = (tag, props, ...kids) => {
    const n = document.createElement(tag);
    Object.assign(n, props);
    n.append(...kids);
    return n;
  };

  let toast = () => {};
  const showError = (err) => {
    toast();
    toast = () => {};
    if (!err) {
      return;
    }
    const message = String(err.message || err);
    if (globalThis.mklvUI && globalThis.mklvUI.toast) {
      toast = globalThis.mklvUI.toast(message, { kind: "error" });
    } else {
      console.error(message);
    }
  };

  // push calls cb on each SCAN_CHANGED of the extension.
  const onChange = (cb) => {
    addEventListener("message", (e) => {
      const d = e.data;
      if (
        e.source === window &&
        e.origin === location.origin &&
        d &&
        d.source === "amasser-ext" &&
        d.type === "SCAN_CHANGED"
      ) {
        cb(d.status);
      }
    });
  };

  const readLayout = () => ask({ type: "SCAN_SETTINGS" });

  // ---- the layout on the sync page ----

  const initLayout = () => {
    const area = $("amasser-layout");
    if (!area) {
      return;
    }
    const errors = $("amasser-layout-errors");
    const preview = $("amasser-layout-preview");
    const gaps = $("amasser-fillgaps");
    // The inputs are in the settings form: their change is not a setting.
    for (const input of [area, gaps]) {
      input.addEventListener("change", (e) => e.stopPropagation());
    }

    const show = () => {
      const r = layoutLib.parseLayout(area.value);
      errors.replaceChildren();
      preview.replaceChildren();
      if (r.errors) {
        area.setAttribute("aria-invalid", "true");
        for (const e of r.errors) {
          errors.append(
            el("li", { textContent: e.line ? `Line ${e.line}: ${e.message}` : e.message }),
          );
        }
        return false;
      }
      area.removeAttribute("aria-invalid");
      for (const b of r.boxes) {
        preview.append(el("li", { textContent: layoutLib.describe(b) }));
      }
      return true;
    };

    let timer = 0;
    const save = () => {
      // An empty layout turns the filing off; a bad layout is not saved.
      if (area.value.trim() !== "" && !show()) {
        return;
      }
      ask({ type: "SCAN_SETTINGS", settings: { layout: area.value, fillGaps: gaps.checked } }).then(
        () => showError(null),
        showError,
      );
    };
    area.addEventListener("input", () => {
      show();
      clearTimeout(timer);
      timer = setTimeout(save, 600);
    });
    area.addEventListener("blur", () => {
      clearTimeout(timer);
      save();
    });
    gaps.addEventListener("change", save);

    readLayout().then((s) => {
      area.value = s.layout || "";
      gaps.checked = !!s.fillGaps;
      show();
      $("amasser-scan-section").hidden = false;
    }, showError);
  };

  // ---- the clone list on the sync page ----

  const initClones = () => {
    const list = $("amasser-clones");
    if (!list) {
      return;
    }
    const render = (clones) => {
      list.replaceChildren();
      $("amasser-clones-section").hidden = clones.length === 0;
      for (const c of clones) {
        const code = el("input", {
          type: "text",
          autocomplete: "off",
          spellcheck: false,
          maxLength: 200,
          placeholder: "Code of the original",
        });
        code.setAttribute(
          "aria-label",
          `Code of the original deck of the clone ${c.slot || c.copyId.slice(0, 8)}`,
        );
        code.setAttribute("autocapitalize", "characters");
        const link = el("button", {
          type: "button",
          className: "button small",
          textContent: "Link",
        });
        const refile = el("button", {
          type: "button",
          className: "button small secondary",
          textContent: "Refile",
        });
        const link1 = () => {
          const text = code.value.trim();
          if (!text) {
            code.focus();
            return;
          }
          code.value = "";
          ask({ type: "CLONE_LINK", copyId: c.copyId, to: { code: text } }).then(load, showError);
        };
        link.addEventListener("click", link1);
        code.addEventListener("keydown", (e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            link1();
          }
        });
        // Refile is a scan of the clone again, in refile mode: the extension has
        // the code, the page does not. The page asks the person to scan it.
        refile.addEventListener("click", () => {
          location.href = "/scan?refile=1";
        });
        list.append(
          el(
            "li",
            {},
            el("span", { className: "slot", textContent: c.slot || "No slot" }),
            code,
            link,
            refile,
          ),
        );
      }
    };
    const load = () => ask({ type: "CLONES_UNLINKED" }).then(render, showError);
    load();
    onChange(load);
  };

  // ---- the scan page ----

  const initScan = () => {
    const root = $("scan-app");
    if (!root) {
      return;
    }
    const statusLine = $("scan-status");
    const queue = $("scan-queue");
    const slotBig = $("scan-slot");
    const code = $("scan-code");
    const box = $("scan-box");
    const mute = $("scan-mute");
    let cloneFor = null; // The queue item of the clone that waits for its original.

    const mode = () => document.querySelector("input[name=scan-mode]:checked").value;
    // The refile button of a clone on the sync page comes here: the page has
    // no code, so the person scans the clone again in refile mode.
    if (new URLSearchParams(location.search).has("refile")) {
      document.querySelector("input[name=scan-mode][value=refile]").checked = true;
    }

    // The sound and the vibration of a scan. The person can mute them.
    let audio = null;
    const feedback = (ok) => {
      if (mute.checked) {
        return;
      }
      try {
        audio ||= new AudioContext();
        const osc = audio.createOscillator();
        const gain = audio.createGain();
        osc.frequency.value = ok ? 880 : 220;
        gain.gain.value = 0.1;
        osc.connect(gain);
        gain.connect(audio.destination);
        osc.start();
        osc.stop(audio.currentTime + 0.12);
      } catch {
        // No audio: the screen still shows the result.
      }
      // A browser blocks the vibration before the first tap on the page.
      if (
        navigator.vibrate &&
        (!navigator.userActivation || navigator.userActivation.hasBeenActive)
      ) {
        navigator.vibrate(ok ? 40 : [60, 40, 60]);
      }
    };

    const label = {
      queued: "Waiting",
      working: "Working",
      owned: "Registered",
      claimed: "Claimed by another user",
      invalid: "Not a deck code",
      error: "Failed",
      clone: "Clone",
      filed: "Filed",
    };

    const render = (items) => {
      queue.replaceChildren();
      for (const it of [...items].reverse()) {
        const line = el(
          "li",
          { className: `scan-item ${it.status}` },
          el("span", { className: "slot", textContent: it.slot || "No slot" }),
          el("span", { className: "state", textContent: label[it.status] || it.status }),
          el("span", { className: "hash", textContent: it.hash }),
        );
        if (it.message) {
          line.append(el("span", { className: "message", textContent: it.message }));
        }
        if (it.status === "error") {
          const retry = el("button", {
            type: "button",
            className: "button small secondary",
            textContent: "Retry",
          });
          retry.addEventListener("click", () =>
            ask({ type: "SCAN_RETRY", id: it.id }).catch(showError),
          );
          line.append(retry);
        }
        if (it.status !== "queued" && it.status !== "working") {
          const drop = el("button", {
            type: "button",
            className: "button small secondary",
            textContent: "Dismiss",
          });
          drop.addEventListener("click", () =>
            ask({ type: "SCAN_DISMISS", id: it.id }).then(refresh, showError),
          );
          line.append(drop);
        }
        queue.append(line);
      }
    };

    const renderStatus = (s) => {
      const banner = $("scan-banner");
      banner.textContent = s.banner || "";
      banner.hidden = !s.banner;
      const eta = s.etaMs ? ` (about ${Math.ceil(s.etaMs / 1000)} s)` : "";
      statusLine.textContent = s.left
        ? `${s.left} deck${s.left === 1 ? "" : "s"} left${eta}`
        : "Nothing left to register";
    };

    const refresh = () =>
      Promise.all([ask({ type: "SCAN_QUEUE" }), ask({ type: "SCAN_STATUS" })]).then(
        ([items, s]) => {
          render(items);
          renderStatus(s);
        },
        showError,
      );

    // The reserved boxes of the layout fill the box picker.
    readLayout().then((s) => {
      const r = layoutLib.parseLayout(s.layout || "");
      for (const b of r.boxes || []) {
        if (b.reserved) {
          box.append(el("option", { value: b.id, textContent: `${b.id} (reserved)` }));
        }
      }
    }, showError);

    const askClone = (item) => {
      cloneFor = item;
      $("scan-clone-code").value = "";
      $("scan-clone-error").hidden = true;
      const d = $("scan-clone-dialog");
      if (!(globalThis.mklvUI && globalThis.mklvUI.open("scan-clone-dialog"))) {
        d.showModal();
      }
      $("scan-clone-code").focus();
    };
    const closeClone = () => {
      $("scan-clone-dialog").close();
      cloneFor = null;
      code.focus();
    };

    const submit = (text) => {
      const opts = { mode: mode(), fileAway: $("scan-file").checked };
      if (box.value) {
        opts.reservedBox = box.value;
      }
      return ask({ type: "SCAN", text, opts }).then(
        (item) => {
          feedback(item.status !== "error");
          slotBig.textContent = item.slot ? `→ ${item.slot}` : item.message || "";
          // A clone code starts with "C-": the extension files it as a clone.
          if (/(^|[^a-z0-9-])c-[a-z0-9]{5}-/i.test(text)) {
            askClone(item);
          }
          return refresh();
        },
        (err) => {
          feedback(false);
          showError(err);
        },
      );
    };

    $("scan-form").addEventListener("submit", (e) => {
      e.preventDefault();
      const text = code.value.trim();
      if (!text) {
        return;
      }
      // The code leaves the field at once: the page keeps nothing of it.
      code.value = "";
      submit(text).then(() => code.focus());
    });

    $("scan-retry-all").addEventListener("click", () =>
      ask({ type: "SCAN_RETRY_ALL" }).catch(showError),
    );
    $("scan-clone-skip").addEventListener("click", closeClone);
    $("scan-clone-link").addEventListener("click", () => {
      const text = $("scan-clone-code").value.trim();
      if (!text || !cloneFor) {
        return;
      }
      $("scan-clone-code").value = "";
      // The clone has its copy ID in the list of unlinked clones: link the
      // newest one. The extension answers only with the copy, not the code.
      ask({ type: "CLONES_UNLINKED" })
        .then((list) => {
          const copy =
            list.find((c) => c.copyId.startsWith(cloneFor.hash)) || list[list.length - 1];
          if (!copy) {
            throw new Error("The clone is not in the list");
          }
          return ask({ type: "CLONE_LINK", copyId: copy.copyId, to: { code: text } });
        })
        .then(closeClone, (err) => {
          $("scan-clone-error").textContent = String(err.message || err);
          $("scan-clone-error").hidden = false;
        });
    });
    $("scan-clone-code").addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        $("scan-clone-link").click();
      }
    });

    // The camera starts only after a click. A scan code is read with the
    // BarcodeDetector of the browser; a browser without it uses the field.
    const video = $("scan-video");
    const note = $("scan-camera-note");
    let stream = null;
    let timer = 0;
    const lastSeen = new Map();
    const stopCamera = () => {
      clearInterval(timer);
      if (stream) {
        for (const t of stream.getTracks()) {
          t.stop();
        }
      }
      stream = null;
      video.hidden = true;
      $("scan-camera").hidden = false;
      $("scan-camera-stop").hidden = true;
    };
    $("scan-camera-stop").addEventListener("click", stopCamera);
    $("scan-camera").addEventListener("click", async () => {
      note.hidden = true;
      if (!("BarcodeDetector" in globalThis) || !navigator.mediaDevices) {
        note.textContent =
          "This browser cannot read a QR code from the camera. Type the code, or use a USB scanner.";
        note.hidden = false;
        return;
      }
      try {
        const detector = new BarcodeDetector({ formats: ["qr_code"] });
        stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: "environment" },
        });
        video.srcObject = stream;
        await video.play();
        video.hidden = false;
        $("scan-camera").hidden = true;
        $("scan-camera-stop").hidden = false;
        let busy = false;
        timer = setInterval(async () => {
          if (busy || video.readyState < 2) {
            return;
          }
          busy = true;
          try {
            for (const b of await detector.detect(video)) {
              const now = Date.now();
              if (now - (lastSeen.get(b.rawValue) || 0) > 3000) {
                submit(b.rawValue);
              }
              lastSeen.set(b.rawValue, now);
            }
          } catch {
            // A frame that cannot be read is skipped.
          } finally {
            busy = false;
          }
        }, 300);
      } catch (err) {
        stopCamera();
        note.textContent = "The camera did not start: " + String(err.message || err);
        note.hidden = false;
      }
    });

    refresh();
    onChange((s) => {
      renderStatus(s);
      ask({ type: "SCAN_QUEUE" }).then(render, showError);
    });
    code.focus();
  };

  // The missing notice: say how to get Amasser, or how to update it.
  const gate = (ready) =>
    Promise.all([bridge.found, capabilities]).then(([version, caps]) => {
      const missing = $("scan-missing");
      if (caps.includes("scan")) {
        ready();
        return true;
      }
      if (missing) {
        const text = version
          ? "Scanning needs Amasser 2.5 or later. Your browser updates extensions on its own within a day."
          : "Scanning needs the Amasser extension.";
        missing.replaceChildren(
          el("p", { textContent: text }),
          el("a", { href: "/", className: "button", textContent: "Get Amasser" }),
        );
      }
      return false;
    });

  gate(() => {
    initLayout();
    initClones();
    initScan();
    const app = $("scan-app");
    if (app) {
      $("scan-missing").hidden = true;
      app.hidden = false;
      $("scan-code").focus();
    }
  });
})();
