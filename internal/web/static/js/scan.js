// The Scan decks section of the sync page (/sync): the Master Vault status,
// the code field, the camera, the queue, the location options and the box
// layout, and the clone list. They show the state of the scan queue that runs
// in the Amasser extension. The page keeps nothing: a deck code goes to the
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

    // The last layout that the extension has, so that the switch can save
    // while the text has an error.
    let savedLayout = "";

    const show = () => {
      errors.replaceChildren();
      preview.replaceChildren();
      area.removeAttribute("aria-invalid");
      // An empty layout is valid: it turns the filing off.
      if (area.value.trim() === "") {
        return true;
      }
      const r = layoutLib.parseLayout(area.value);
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
      // A bad layout is not saved: the switch saves with the last good one.
      const layout = show() ? area.value : savedLayout;
      ask({ type: "SCAN_SETTINGS", settings: { layout, fillGaps: gaps.checked } }).then(() => {
        savedLayout = layout;
        showError(null);
      }, showError);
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
      savedLayout = area.value;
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
    const section = $("amasser-clones-section");
    const render = (clones) => {
      // A change of the queue must not erase a code that the person types.
      if (
        list.contains(document.activeElement) ||
        [...list.querySelectorAll("input")].some((i) => i.value !== "")
      ) {
        pending = clones;
        return;
      }
      pending = null;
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
          ask({ type: "CLONE_LINK", copyId: c.copyId, to: { code: text } }).then(() => {
            // Remove only this row: the codes typed in the other rows stay.
            const row = code.closest("li");
            const next = row.nextElementSibling || row.previousElementSibling;
            row.remove();
            $("amasser-clones-section").hidden = list.children.length === 0;
            const target = (next && next.querySelector("input")) || section.querySelector("h2");
            if (target) {
              target.tabIndex = target.tabIndex < 0 ? -1 : target.tabIndex;
              target.focus();
            }
            load();
          }, showError);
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
          document.querySelector("input[name=scan-mode][value=refile]").checked = true;
          $("scan-refile-note").hidden = false;
          const target = $("scan-code");
          if (target) {
            target.scrollIntoView({ block: "center" });
            target.focus();
          }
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
    let pending = null;
    const load = () => ask({ type: "CLONES_UNLINKED" }).then(render, showError);
    load();
    onChange(() => load());
    // The rows that waited for the typing are rebuilt when it ends.
    list.addEventListener("focusout", () => {
      setTimeout(() => {
        if (pending) {
          render(pending);
        }
      }, 0);
    });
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
    const cloneQueue = []; // The clones that wait for the dialog, first in first out.
    let linkingFor = null; // The clone whose link is on its way.

    const mode = () => document.querySelector("input[name=scan-mode]:checked").value;
    // Refile mode stays until the person leaves it: say so next to the code field.
    const showMode = () => {
      $("scan-refile-note").hidden = mode() !== "refile";
    };
    for (const r of document.querySelectorAll("input[name=scan-mode]")) {
      r.addEventListener("change", showMode);
    }
    $("scan-back-add").addEventListener("click", () => {
      document.querySelector("input[name=scan-mode][value=add]").checked = true;
      showMode();
      $("scan-code").focus();
    });
    // The refile button of a clone on the sync page comes here: the page has
    // no code, so the person scans the clone again in refile mode.
    if (new URLSearchParams(location.search).has("refile")) {
      document.querySelector("input[name=scan-mode][value=refile]").checked = true;
    }
    showMode();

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
      linked: "Already linked",
      filed: "Filed",
    };

    const render = (items) => {
      queue.replaceChildren();
      for (const it of [...items].reverse()) {
        const line = el(
          "li",
          { className: `scan-item ${it.status}` },
          el("span", { className: "slot", textContent: it.slot || "No slot" }),
          el("span", {
            className: "state",
            textContent:
              it.clone === true && it.deckId ? label.linked : label[it.status] || it.status,
          }),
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
    const nolayout = $("scan-nolayout");
    const fileAway = $("scan-file");
    let layoutBlank = false;
    const showNoLayout = () => {
      nolayout.hidden = !(layoutBlank && fileAway.checked);
    };
    fileAway.addEventListener("change", showNoLayout);
    readLayout().then((s) => {
      layoutBlank = (s.layout || "").trim() === "";
      showNoLayout();
      const r = layoutLib.parseLayout(s.layout || "");
      for (const b of r.boxes || []) {
        if (b.reserved) {
          box.append(el("option", { value: b.id, textContent: `${b.id} (reserved)` }));
        }
      }
    }, showError);

    const showClone = (item) => {
      cloneFor = item;
      $("scan-clone-text").textContent =
        `This is a clone (${item.slot || "no slot"}, ${String(item.hash || "").slice(0, 8)}). ` +
        "Scan the original deck, or skip.";
      $("scan-clone-code").value = "";
      $("scan-clone-error").hidden = true;
      // showModal, not mklvUI.open: that one writes ?dialog= to the URL, and a
      // reload would open an empty modal.
      $("scan-clone-dialog").showModal();
      $("scan-clone-code").focus();
    };
    // A clone that comes while the dialog is open waits: the typed original
    // must go to the clone that the dialog shows.
    const askClone = (item) => {
      // A second read of the same clone (a USB scanner, a double Enter) is no new clone.
      if (
        (cloneFor && cloneFor.copyId === item.copyId) ||
        cloneQueue.some((q) => q.copyId === item.copyId)
      ) {
        return;
      }
      if (cloneFor) {
        cloneQueue.push(item);
      } else {
        showClone(item);
      }
    };
    const closeClone = () => {
      const d = $("scan-clone-dialog");
      if (d.open) {
        d.close();
      }
    };
    // Skip, Link and Escape all end here: the typed code never stays.
    $("scan-clone-dialog").addEventListener("close", () => {
      $("scan-clone-code").value = "";
      cloneFor = null;
      // A queued clone may be linked meanwhile (another tab, the sync page).
      const advance = (unlinked) => {
        if (unlinked) {
          const keep = cloneQueue.filter((q) => unlinked.some((c) => c.copyId === q.copyId));
          cloneQueue.splice(0, cloneQueue.length, ...keep);
        }
        if (cloneFor) {
          return; // A new clone took the dialog while the list came.
        }
        const next = cloneQueue.shift();
        if (next) {
          showClone(next);
        } else {
          code.focus();
        }
      };
      if (cloneQueue.length === 0) {
        advance(null);
      } else {
        ask({ type: "CLONES_UNLINKED" }).then(advance, () => advance(null));
      }
    });
    // A reload with ?dialog= must not leave a modal open without a clone.
    if ($("scan-clone-dialog").open) {
      $("scan-clone-dialog").close();
    }

    const submit = (text) => {
      const opts = { mode: mode(), fileAway: $("scan-file").checked };
      if (box.value) {
        opts.reservedBox = box.value;
      }
      return ask({ type: "SCAN", text, opts }).then(
        (item) => {
          feedback(item.status !== "error");
          slotBig.textContent = item.slot ? `→ ${item.slot}` : item.message || "";
          // The extension says which scan is a clone. Never guess it here: a
          // wrong guess would link the wrong copy.
          // Only a clone without a deck and in the unlinked list gets the dialog:
          // a linked clone is a normal row, and the camera goes on with the next deck.
          if (
            item.clone === true &&
            item.status !== "error" &&
            item.copyId &&
            item.deckId === null
          ) {
            return ask({ type: "CLONES_UNLINKED" }).then(
              (list) => {
                if (list.some((c) => c.copyId === item.copyId)) {
                  askClone(item);
                }
                return refresh();
              },
              (err) => {
                showError(err);
                return refresh();
              },
            );
          }
          return refresh();
        },
        (err) => {
          feedback(false);
          showError(err);
        },
      );
    };

    // The section is in the settings form: Enter must not submit the form.
    const add = () => {
      const text = code.value.trim();
      if (!text) {
        return;
      }
      // The code leaves the field at once: the page keeps nothing of it.
      code.value = "";
      submit(text).then(() => code.focus());
    };
    $("scan-add").addEventListener("click", add);
    code.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        add();
      }
    });

    $("scan-retry-all").addEventListener("click", () =>
      ask({ type: "SCAN_RETRY_ALL" }).catch(showError),
    );
    $("scan-clone-skip").addEventListener("click", closeClone);
    $("scan-clone-link").addEventListener("click", () => {
      const target = cloneFor;
      const text = $("scan-clone-code").value.trim();
      if (!text || !target || linkingFor === target) {
        return;
      }
      linkingFor = target;
      $("scan-clone-code").value = "";
      // Link exactly the clone of the scan, and only while it is still unlinked.
      // Never fall back to another clone.
      ask({ type: "CLONES_UNLINKED" })
        .then((list) => {
          if (!list.some((c) => c.copyId === target.copyId)) {
            throw new Error("This clone is already linked or gone");
          }
          return ask({ type: "CLONE_LINK", copyId: target.copyId, to: { code: text } });
        })
        .then(
          () => {
            if (linkingFor === target) {
              linkingFor = null;
            }
            if (cloneFor === target) {
              $("scan-clone-code").value = "";
              closeClone();
            }
          },
          (err) => {
            if (linkingFor === target) {
              linkingFor = null;
            }
            if (cloneFor === target) {
              $("scan-clone-code").value = "";
              $("scan-clone-error").textContent = String(err.message || err);
              $("scan-clone-error").hidden = false;
            }
          },
        );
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
    let starting = false;
    const stopCamera = () => {
      lastSeen.clear();
      const stage = $("scan-stage");
      const hadFocus = stage.contains(document.activeElement);
      clearInterval(timer);
      if (stream) {
        for (const t of stream.getTracks()) {
          t.stop();
        }
      }
      stream = null;
      stage.hidden = true;
      $("scan-camera").hidden = false;
      if (hadFocus) {
        $("scan-camera").focus();
      }
    };
    $("scan-camera-stop").addEventListener("click", stopCamera);
    $("scan-camera").addEventListener("click", async () => {
      // One stream at a time: a second start would orphan the first.
      if (stream || starting) {
        return;
      }
      note.hidden = true;
      if (!("BarcodeDetector" in globalThis) || !navigator.mediaDevices) {
        note.textContent =
          "This browser cannot read a QR code from the camera. Type the code, or use a USB scanner.";
        note.hidden = false;
        return;
      }
      starting = true;
      try {
        const detector = new BarcodeDetector({ formats: ["qr_code"] });
        stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: "environment" },
        });
        // A track that ends (the camera is taken, unplugged) ends the scan.
        for (const t of stream.getTracks()) {
          t.addEventListener("ended", stopCamera);
        }
        video.srcObject = stream;
        await video.play();
        if (document.hidden) {
          stopCamera();
          return;
        }
        $("scan-stage").hidden = false;
        $("scan-camera").hidden = true;
        $("scan-camera-stop").focus();
        let busy = false;
        timer = setInterval(async () => {
          if (busy || video.readyState < 2) {
            return;
          }
          busy = true;
          try {
            const codes = await detector.detect(video);
            const now = Date.now();
            for (const [k, t] of lastSeen) {
              if (now - t > 3000) {
                lastSeen.delete(k);
              }
            }
            for (const b of codes) {
              if (!stream) {
                break;
              }
              if (now - (lastSeen.get(b.rawValue) || 0) > 3000) {
                if (cloneFor && linkingFor === cloneFor) {
                  // A link is on its way: this read is not for it, and not for the next clone.
                } else if (cloneFor) {
                  // The clone dialog is open: this is the original, not a new scan.
                  $("scan-clone-code").value = b.rawValue;
                  $("scan-clone-link").click();
                } else {
                  submit(b.rawValue);
                }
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
      } finally {
        starting = false;
      }
    });
    // A hidden tab or a closed page must not keep the camera on.
    document.addEventListener("visibilitychange", () => {
      if (document.hidden && stream) {
        stopCamera();
      }
    });
    addEventListener("pagehide", stopCamera);

    refresh();
    onChange((s) => {
      renderStatus(s);
      ask({ type: "SCAN_QUEUE" }).then(render, showError);
    });
  };

  // ---- the Master Vault status at the top of the section ----

  const initMV = () => {
    const box = $("scan-mv");
    const button = (text, secondary, onClick) => {
      const b = el("button", {
        type: "button",
        className: secondary ? "button small secondary" : "button small",
        textContent: text,
      });
      b.addEventListener("click", onClick);
      return b;
    };
    const render = (st) => {
      const mv = (st.accounts || []).filter((a) => a.site === "mv");
      const out = mv.filter((a) => a.signedOut);
      const denied = Boolean(st.access) && st.access.mv !== true;
      let text = "Master Vault: no account yet";
      if (mv.length > 0) {
        text =
          out.length > 0
            ? "Master Vault: signed out"
            : `Master Vault: signed in as ${mv.map((a) => a.username || a.id).join(", ")}`;
      }
      if (denied) {
        text += " · not allowed";
      }
      const kids = [el("span", { className: "scan-mv-text", textContent: text })];
      if (mv.length === 0 || out.length > 0) {
        kids.push(
          button("Sign in", true, () =>
            window.open("https://www.keyforgegame.com/my-decks", "_blank", "noopener"),
          ),
        );
      }
      // The extension opens its own page for the grant: only a click there can grant it.
      if (denied) {
        const allow = button("Allow", false, () =>
          ask({ type: "ALLOW_SITE", site: "mv" }).catch(showError),
        );
        allow.setAttribute("aria-label", "Allow Amasser to use Master Vault");
        kids.push(allow);
      }
      box.replaceChildren(...kids);
    };
    const load = () => ask({ type: "GET_STATE" }).then(render, () => {});
    load();
    // The grant and the sign-in happen in other tabs: look again on return.
    addEventListener("focus", load);
    document.addEventListener("visibilitychange", () => {
      if (!document.hidden) {
        load();
      }
    });
  };

  // Without the capability "scan" the section stays hidden.
  const gate = (ready) =>
    Promise.all([bridge.found, capabilities]).then(([, caps]) => {
      if (caps.includes("scan")) {
        ready();
        return true;
      }
      // The section stays hidden. A person who came from /scan gets the reason.
      const needs = $("scan-needs");
      if (needs && location.hash === "#scan-app") {
        needs.hidden = false;
      }
      return false;
    });

  gate(() => {
    const app = $("scan-app");
    if (!app) {
      return;
    }
    // The section is in the settings form: nothing in it is a setting.
    app.addEventListener("change", (e) => e.stopPropagation());
    initLayout();
    initClones();
    initScan();
    initMV();
    app.hidden = false;
    // /scan sends the person here: the section was hidden when the browser jumped.
    // The form around it shows when amasser.js has the state: wait for it.
    if (location.hash === "#scan-app") {
      let tries = 0;
      const go = () => {
        app.scrollIntoView();
        $("scan-code").focus();
      };
      const jump = () => {
        if (app.offsetParent) {
          go();
          // The browser's own jump to the fragment ends in a blur: focus again after it.
          if (document.readyState !== "complete") {
            addEventListener("load", () => setTimeout(go, 0), { once: true });
          } else {
            setTimeout(go, 100);
          }
        } else if (++tries < 50) {
          setTimeout(jump, 100);
        }
      };
      jump();
    }
  });
})();
