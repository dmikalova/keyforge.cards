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

  // The Enter that ends an IME composition picks a word and must not submit.
  // Safari gives that Enter only as keyCode 229.
  const composing = (e) => e.isComposing || e.keyCode === 229;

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

  // The settings of the scan: the layout and, with the Archivist, enabled, rescan
  // and fill. A change sends only the fields that changed: the extension keeps
  // the others, so an old tab cannot overwrite what another tab set.
  let settingsRead = null;
  const readLayout = () => {
    // A read that failed is not kept: the next one asks again.
    settingsRead ||= ask({ type: "SCAN_SETTINGS" }).catch((err) => {
      settingsRead = null;
      throw err;
    });
    return settingsRead;
  };
  // The saves go one after the other: a later one never starts before the one
  // before it has its answer, so a slow answer cannot put an old value back.
  let saves = Promise.resolve();
  const saveSettings = (patch) => {
    const run = () => ask({ type: "SCAN_SETTINGS", settings: patch });
    const p = saves.catch(() => {}).then(run);
    saves = p;
    return p;
  };
  // whenRead runs apply with the settings once they are read. A read that failed
  // is tried again on a "retry" event (the Retry button, the next change of the
  // scan); until then the parts that need the settings stay as they were.
  const whenRead = (apply, onFail) => {
    let done = false;
    const go = () => {
      if (done) {
        return;
      }
      readLayout().then((s) => {
        if (!done) {
          done = true;
          apply(s);
        }
      }, onFail || showError);
    };
    addEventListener("amasser-settings-retry", go);
    go();
  };
  // The Archivist is the engine that assigns the location itself (capability
  // scan-archivist). arch is what the parts of the page share about it.
  const arch = { enabled: false };
  const archivist = () => caps.includes("scan-archivist");

  // ---- the layout on the sync page ----

  // The example is the layout of the person who asked for the editor: A1 and
  // A2 hold 100 decks, A1 only 60 (sleeved), then B3 to E6.
  // The example is one group: the letters A to F, a dash, and the numbers 1 to 10
  // after it (A-1 to F-10), 100 slots in each box.
  const example = () => ({
    v: 2,
    groups: [
      {
        primary: { kind: "letters", from: "A", to: "F" },
        sep: "-",
        secondary: { from: 1, to: 10 },
        capacity: 100,
        ...(archivist() ? { pad: true } : {}),
      },
    ],
  });

  // The setting holds at most 20000 characters.
  const maxLayoutText = 20000;

  // ---- the mask of a deck code ----
  // A deck code is XXXXX-XXXXX-XXXXX, and a clone's is C-XXXXX-XXXXX-XXXXX. The
  // field puts what is typed or pasted in that shape as it goes: capitals and
  // digits only, a hyphen after each 5, and the caret stays after the same
  // character. A link (a text with : or / or http) is left as it is: a USB scanner
  // that types one key by key must not get a code made of its letters, and the
  // extension reads the link. A deck ID (a UUID) is sent as a deck link. A code
  // goes nowhere but the field and the request: it is never stored or logged.
  const UUID_TEXT = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
  // A link has a scheme at its start or a slash.
  const isLink = (raw) => /^\s*[a-z][a-z0-9+.-]*:|\//i.test(raw);
  // The start of a deck ID (8, 4, 4, 4, 12 hex digits with hyphens): a scanner
  // that types one key by key is not cut into a code.
  const isUuidPrefix = (raw) => {
    const parts = raw.split("-");
    const max = [8, 4, 4, 4, 12];
    return (
      parts.length >= 2 &&
      parts.length <= 5 &&
      parts[0].length === 8 &&
      parts.every((p, i) => p.length <= max[i] && /^[0-9a-f]*$/i.test(p))
    );
  };
  // The first 8 hex digits were typed as a code, "0123A-BCD": the hyphen of the
  // ID that follows them shows that it is an ID. Put the digits back together.
  const unformatUuid = (raw) => {
    const m = /^([0-9a-f]{5})-([0-9a-f]{3})-([0-9a-f-]*)$/i.exec(raw);
    return m ? `${m[1]}${m[2]}-${m[3]}` : raw;
  };
  const alnumCount = (raw) => {
    const t = raw.trim();
    return (/^c-/i.test(t) ? t.slice(2) : t).replace(/[^A-Za-z0-9]/g, "").length;
  };
  // Text that the mask leaves as it is: a link, a deck ID, or more than a code has
  // (15 letters and digits): it stays in view, so that the person sees the error.
  const asIs = (raw) => isLink(raw) || isUuidPrefix(raw) || alnumCount(raw) > 15;
  const formatCode = (raw) => {
    const t = String(raw).trim();
    if (asIs(t)) {
      return isLink(t) ? String(raw) : String(raw).toUpperCase();
    }
    if (UUID_TEXT.test(t)) {
      return t.toUpperCase();
    }
    const clone = /^c-/i.test(t);
    const chars = (clone ? t.slice(2) : t)
      .toUpperCase()
      .replace(/[^A-Z0-9]/g, "")
      .slice(0, 15);
    const groups = chars.match(/.{1,5}/g) || [];
    return (clone ? "C-" : "") + groups.join("-");
  };
  // codeToSend is what the extension gets: the text of the field, a bare deck ID
  // as the deck link that the extension reads.
  const codeToSend = (text) =>
    UUID_TEXT.test(text) ? `https://www.keyforgegame.com/deck-details/${text.toLowerCase()}` : text;
  // cloneTarget is what CLONE_LINK gets for the original: a deck ID (typed, or in a
  // deck link) goes as deckId, and any other text as code.
  const cloneTarget = (text) => {
    const m =
      /(?:^|\/(?:deck-details|decks)\/)([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?![0-9a-f-])/i.exec(
        text.trim(),
      );
    return m ? { deckId: m[1].toLowerCase() } : { code: text };
  };
  const maskCode = (input) => {
    let composingNow = false;
    // apply puts raw in shape and the caret after the same count of characters.
    const apply = (raw0, caret) => {
      const raw = unformatUuid(raw0);
      if (raw !== raw0) {
        caret = raw.length;
      }
      if (asIs(raw)) {
        const out = isLink(raw) ? raw : raw.toUpperCase();
        if (input.value !== out) {
          input.value = out;
          input.setSelectionRange(Math.min(caret, out.length), Math.min(caret, out.length));
        }
        return;
      }
      const before = formatCode(raw.slice(0, caret));
      const out = formatCode(raw);
      // The caret goes after as many letters and digits as were before it.
      const n = before.replace(/[^A-Z0-9]/g, "").length - (/^C-/.test(before) ? 1 : 0);
      let at = /^C-/.test(out) ? 2 : 0;
      let seen = 0;
      while (at < out.length && seen < n) {
        if (out[at] !== "-") {
          seen++;
        }
        at++;
      }
      input.value = out;
      input.setSelectionRange(at, at);
    };
    const now = () => apply(input.value, input.selectionStart ?? input.value.length);
    input.addEventListener("input", (e) => {
      // A composition (an IME) is not touched until it ends.
      if (composingNow || e.isComposing) {
        return;
      }
      now();
    });
    input.addEventListener("compositionstart", () => {
      composingNow = true;
    });
    input.addEventListener("compositionend", () => {
      composingNow = false;
      now();
    });
    input.addEventListener("paste", (e) => {
      const text = e.clipboardData && e.clipboardData.getData("text");
      if (typeof text !== "string") {
        return;
      }
      // The whole text goes in: a link is read by the extension as it is.
      e.preventDefault();
      const s = input.selectionStart ?? input.value.length;
      const end = input.selectionEnd ?? s;
      apply(input.value.slice(0, s) + text.trim() + input.value.slice(end), s + text.trim().length);
    });
    // Backspace over a hyphen takes the letter before it; Delete the one after it.
    // A phone keyboard sends no key to keydown (229): beforeinput has the same two cases.
    const over = (back) => {
      const s = input.selectionStart;
      if (s === null || s !== input.selectionEnd || asIs(input.value)) {
        return false;
      }
      const v = input.value;
      if (back && s >= 2 && v[s - 1] === "-") {
        apply(v.slice(0, s - 2) + v.slice(s), s - 2);
        return true;
      }
      if (!back && v[s] === "-" && s + 2 <= v.length) {
        apply(v.slice(0, s + 1) + v.slice(s + 2), s + 1);
        return true;
      }
      return false;
    };
    input.addEventListener("keydown", (e) => {
      if (e.isComposing || (e.key !== "Backspace" && e.key !== "Delete")) {
        return;
      }
      if (over(e.key === "Backspace")) {
        e.preventDefault();
      }
    });
    input.addEventListener("beforeinput", (e) => {
      if (e.isComposing || composingNow) {
        return;
      }
      if (e.inputType === "deleteContentBackward" || e.inputType === "deleteContentForward") {
        if (over(e.inputType === "deleteContentBackward")) {
          e.preventDefault();
        }
      }
    });
  };

  const initLayout = () => {
    const area = $("amasser-layout");
    if (!area) {
      return;
    }
    const areaErrors = $("amasser-layout-errors");
    const general = $("amasser-layout-general");
    const preview = $("amasser-layout-preview");
    const gaps = $("amasser-fillgaps");
    const groupsEl = $("amasser-groups");
    const formEl = $("amasser-layout-form");
    const textNote = $("amasser-layout-text-note");
    const convert = $("amasser-layout-convert");
    const advanced = $("amasser-layout-advanced");
    // The inputs are in the settings form: their change is not a setting.
    for (const input of [area, gaps]) {
      input.addEventListener("change", (e) => e.stopPropagation());
    }

    // The last layout that the extension has, so that the switch can save
    // while the layout has an error.
    let savedLayout = "";
    // The layout that the next save sends, or null while the layout has an error.
    let candidate = "";
    // "form": the groups are the layout. "text": an old text layout, or text
    // that is not a layout yet, lives in the text area.
    let mode = "form";
    let uid = 0;

    const num = (v) => (String(v).trim() === "" ? NaN : Number(v));
    const text = (props) =>
      el("input", {
        type: "text",
        autocomplete: "off",
        spellcheck: false,
        autocapitalize: "characters",
        maxLength: 30,
        ...props,
      });
    const small = (label, onClick, secondary = true) => {
      const b = el("button", {
        type: "button",
        className: secondary ? "button small secondary" : "button small",
        textContent: label,
      });
      b.addEventListener("click", onClick);
      return b;
    };

    // ---- reading and writing the form ----

    // The kind of the primary index comes from its ends: letters at both, or
    // numbers at both. The letters can have different lengths (A to CC).
    const kindOfEnds = (a, b) => {
      const one = (v) => {
        const t = v.trim().toUpperCase();
        return /^[A-Z]+$/.test(t) ? "letters" : /^\d+$/.test(t) ? "numbers" : "";
      };
      const k = one(a);
      // An empty end stands for the default end of the kind.
      return k !== "" && (b.trim() === "" || k === one(b)) ? k : null;
    };

    // The boxes with their own capacity, the reserved ranges and the leading
    // zeros of an old layout are not edited here: a group keeps
    // them as they were, and the advanced editor changes them.
    let blockedKeep = [];

    // readGroup makes the spec of one row. A field that is empty or not a
    // number becomes NaN: the check says so next to the row.
    const readGroup = (li) => {
      const q = (name) => li.querySelector(`[data-f="${name}"]`);
      const upper = (name) => q(name).value.trim().toUpperCase();
      const kept = li._kept || {};
      const g = {};
      // The prefix is any text, exactly as typed.
      // An extension without the Archivist takes only A-Z 0-9 . _ - in a prefix.
      const prefix = archivist()
        ? amasserLayout.cleanPrefix(q("prefix").value)
        : q("prefix").value.trim().toUpperCase();
      if (prefix) {
        g.prefix = prefix;
      }
      const kind = kindOfEnds(q("from").value, q("to").value);
      const given = (name) => q(name).value.trim() !== "";
      if (kind === "letters") {
        g.primary = { kind, from: upper("from") };
        if (given("to")) {
          g.primary.to = upper("to");
        } else if (!archivist()) {
          g.primary.to = amasserLayout.defaultTo(g.primary.from, "letters") || undefined;
        }
      } else if (kind === "numbers") {
        g.primary = { kind, from: num(q("from").value) };
        if (given("to")) {
          g.primary.to = num(q("to").value);
        } else if (!archivist() && Number.isInteger(g.primary.from)) {
          g.primary.to = Number(amasserLayout.defaultTo(g.primary.from, "numbers"));
        }
        if (kept.primaryZeros) {
          g.primary.leadingZeros = kept.primaryZeros;
        }
      } else {
        // No kind: both ends must be letters or both numbers. The check says so.
        g.primary = { kind: "", from: upper("from") };
        if (given("to")) {
          g.primary.to = upper("to");
        }
      }
      if (q("second").checked) {
        // Like the primary index, the kind comes from the two ends: letters or numbers.
        const sk = kindOfEnds(q("sfrom").value, q("sto").value);
        if (sk === "letters") {
          g.secondary = { kind: sk, from: upper("sfrom") };
          if (given("sto")) {
            g.secondary.to = upper("sto");
          } else if (!archivist()) {
            g.secondary.to = amasserLayout.defaultTo(g.secondary.from, "letters");
          }
        } else if (sk === "numbers") {
          g.secondary = { from: num(q("sfrom").value) };
          if (given("sto")) {
            g.secondary.to = num(q("sto").value);
          } else if (!archivist() && Number.isInteger(g.secondary.from)) {
            g.secondary.to = Number(amasserLayout.defaultTo(g.secondary.from, "numbers"));
          }
          if (kept.secondaryZeros) {
            g.secondary.leadingZeros = kept.secondaryZeros;
          }
        } else {
          g.secondary = { kind: "", from: upper("sfrom") };
          if (given("sto")) {
            g.secondary.to = upper("sto");
          }
        }
        // The separator is any text, exactly as typed.
        const sep = archivist()
          ? amasserLayout.cleanPrefix(q("sep").value)
          : q("sep").value.trim().toUpperCase();
        if (sep) {
          g.sep = sep;
        }
      }
      g.capacity = num(q("capacity").value);
      if (kept.perBox) {
        g.perBox = kept.perBox;
      }
      // A group stored without pad stays without it until the box is changed:
      // the engine reads it by the old rule, and a new key would rename the slots.
      if (archivist() && (kept.pad !== undefined || li._padTouched)) {
        g.pad = q("pad").checked;
      }
      if (q("reserved").checked) {
        g.reserved = true;
      }
      return g;
    };

    const readForm = () => {
      const spec = { v: 2, groups: [...groupsEl.children].map(readGroup) };
      if (blockedKeep.length > 0) {
        spec.blocked = blockedKeep;
      }
      return spec;
    };

    // The fields of a group sit in lines, each with a label that shows. An
    // input is as wide as its content needs (the class says how wide).
    const fld = (label, input, size) => {
      const id = "lay" + ++uid;
      input.id = id;
      input.classList.add("in-" + size);
      return el(
        "div",
        { className: "fld" },
        el("label", { htmlFor: id, textContent: label }),
        input,
      );
    };
    const line = (name, ...kids) => {
      const id = "lay" + ++uid;
      const box = el(
        "div",
        { className: "group-line", role: "group" },
        el("span", { className: "group-line-label", textContent: name }),
        ...kids,
      );
      box.firstChild.id = id;
      box.setAttribute("aria-labelledby", id);
      return box;
    };
    const check = (label, input) => {
      const id = "lay" + ++uid;
      input.id = id;
      return el(
        "label",
        { className: "check", htmlFor: id },
        input,
        " ",
        el("span", { textContent: label }),
      );
    };

    const groupRow = (g) => {
      const li = el("li", { className: "group-row" });
      const box = el("fieldset", { className: "group" });
      const legend = el("legend", { className: "group-title", textContent: "Group" });
      const prefix = text(
        archivist()
          ? { maxLength: 32, autocapitalize: "off", placeholder: "none" }
          : { maxLength: 8, placeholder: "none" },
      );
      const from = text({ maxLength: 8 });
      const to = text({ maxLength: 8 });
      const second = el("input", { type: "checkbox" });
      const sep = text(
        archivist()
          ? { maxLength: 32, autocapitalize: "off", placeholder: "none" }
          : { maxLength: 3, placeholder: "none" },
      );
      const sfrom = text({ maxLength: 8 });
      const sto = text({ maxLength: 8 });
      const capacity = text({ inputMode: "numeric", maxLength: 5 });
      const pad = el("input", { type: "checkbox" });
      const padHelp = el("p", {
        className: "hint pad-help",
        textContent:
          "Without zero padding, slot names can run into each other when a group has more than 9 boxes or a capacity above 100; padding avoids this.",
      });
      // The same, as a note (not an error) while the preview is in that case.
      const padNote = el("p", {
        className: "mk-notice mk-warn pad-note",
        role: "status",
        hidden: true,
        textContent:
          "Without zero padding, slot names can run into each other when a group has more than 9 boxes or a capacity above 100; padding avoids this.",
      });
      const padHint = el("p", {
        className: "hint pad-legacy",
        textContent:
          "Stored without a padding setting: the slots have at least 2 digits. Changing this changes the slot names.",
      });
      const reserved = el("input", { type: "checkbox" });
      for (const [name, input] of Object.entries({
        prefix,
        from,
        to,
        second,
        sep,
        sfrom,
        sto,
        capacity,
        pad,
        reserved,
      })) {
        input.dataset.f = name;
      }
      const secondFields = el(
        "div",
        { className: "group-line sub" },
        fld("Separator", sep, "sep"),
        fld("From", sfrom, "idx"),
        fld("To", sto, "idx"),
      );
      const errs = el("ul", { className: "layout-errors", role: "status" });
      errs.id = "lay" + ++uid;
      box.setAttribute("aria-describedby", errs.id);
      const sum = el("div", { className: "group-summary" });
      sum.dataset.part = "summary";
      const prefixHint = archivist()
        ? []
        : [
            el("p", {
              className: "hint",
              textContent: "This Amasser takes up to 8 of A-Z 0-9 . _ - in a prefix.",
            }),
          ];
      box.append(
        legend,
        el("div", { className: "group-line" }, fld("Prefix", prefix, "prefix"), ...prefixHint),
        line("Primary index", fld("From", from, "idx"), fld("To", to, "idx")),
        check("Secondary index", second),
        secondFields,
        el(
          "div",
          { className: "group-line" },
          fld("Capacity", capacity, "num"),
          ...(archivist() ? [check("Pad with leading zeros", pad), padHelp, padHint, padNote] : []),
        ),
        sum,
        errs,
        check("Reserved: keep these boxes out of the automatic fill", reserved),
        el(
          "div",
          { className: "row group-actions" },
          small("Move up", () => move(li, -1)),
          small("Move down", () => move(li, 1)),
          (() => {
            const b = small("Remove group", () => {
              const next = li.nextElementSibling || li.previousElementSibling;
              li.remove();
              numberRows();
              changed();
              (next ? next.querySelector("input") : $("amasser-group-add")).focus();
            });
            b.className = "button small danger remove-group";
            return b;
          })(),
        ),
      );
      const sync = () => {
        const k = kindOfEnds(from.value, to.value);
        // An empty end shows the end that it stands for.
        to.placeholder = (k && amasserLayout.defaultTo(from.value.trim().toUpperCase(), k)) || "";
        const sk = kindOfEnds(sfrom.value, sto.value);
        sto.placeholder =
          (sk && amasserLayout.defaultTo(sfrom.value.trim().toUpperCase(), sk)) || "";
        secondFields.hidden = !second.checked;
      };
      from.addEventListener("input", sync);
      sfrom.addEventListener("input", sync);
      second.addEventListener("change", sync);
      // A value is put in order when the field is left or changed, never while
      // it is typed: a key must not change the text under the cursor.
      box.addEventListener("change", (e) => {
        const t = e.target;
        if (t.type === "text" && t.dataset.f !== "prefix" && t.dataset.f !== "sep") {
          t.value = t.value.trim().toUpperCase();
          sync();
        }
      });
      // Fill the row from a group of the spec.
      const p = g.primary || { kind: "letters" };
      prefix.value = g.prefix || "";
      from.value = p.from === undefined ? "" : p.from;
      to.value = p.to === undefined ? "" : p.to;
      if (g.secondary) {
        second.checked = true;
        sep.value = g.sep || "";
        sfrom.value = g.secondary.from;
        sto.value = g.secondary.to === undefined ? "" : g.secondary.to;
      }
      li._kept = {
        pad: g.pad,
        perBox: g.perBox,
        primaryZeros: p.leadingZeros,
        secondaryZeros: g.secondary && g.secondary.leadingZeros,
      };
      capacity.value = g.capacity === undefined ? "" : g.capacity;
      // A layout stored before pad pads (at least 2 digits): its box shows checked.
      pad.checked = g.pad !== false;
      padHint.hidden = g.pad !== undefined;
      const showPadNote = () => {
        padNote.hidden = pad.checked || !(Number(capacity.value) > 100);
        padHelp.hidden = !padNote.hidden;
      };
      capacity.addEventListener("input", showPadNote);
      pad.addEventListener("change", showPadNote);
      showPadNote();
      pad.addEventListener("change", () => {
        li._padTouched = true;
        padHint.hidden = true;
      });
      reserved.checked = g.reserved === true;
      sync();
      li.append(box);
      return li;
    };

    // numberRows gives each group its number: the legend and the button names.
    const numberRows = () => {
      [...groupsEl.children].forEach((li, i) => {
        const n = i + 1;
        li.querySelector(".group-title").textContent = "Group " + n;
        const [up, down, remove] = li.querySelectorAll(".group-actions button");
        up.disabled = i === 0;
        down.disabled = i === groupsEl.children.length - 1;
        up.setAttribute("aria-label", "Move group " + n + " up");
        down.setAttribute("aria-label", "Move group " + n + " down");
        remove.setAttribute("aria-label", "Remove group " + n);
      });
    };

    const move = (li, by) => {
      const other = by < 0 ? li.previousElementSibling : li.nextElementSibling;
      if (!other) {
        return;
      }
      if (by < 0) {
        groupsEl.insertBefore(li, other);
      } else {
        groupsEl.insertBefore(other, li);
      }
      numberRows();
      changed();
      // A disabled button cannot keep the focus: use the one that can move again.
      const buttons = li.querySelectorAll(".group-actions button");
      (buttons[by < 0 ? 0 : 1].disabled
        ? buttons[by < 0 ? 1 : 0]
        : buttons[by < 0 ? 0 : 1]
      ).focus();
    };

    // load puts a spec in the rows.
    const load = (spec) => {
      groupsEl.replaceChildren(...spec.groups.map(groupRow));
      blockedKeep = Array.isArray(spec.blocked) ? spec.blocked : [];
      numberRows();
    };

    // ---- checking and showing ----

    const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

    // grid shows the boxes of a group as a short list: the first two boxes and
    // the last one, each as "Box A000 - A099" (its first and last slot).
    const grid = (holder, boxes, n) => {
      const items = boxes.length > 3 ? [boxes[0], boxes[1], null, boxes[boxes.length - 1]] : boxes;
      const list = el(
        "ul",
        { className: "box-ends" },
        ...items.map((b) =>
          b === null
            ? el("li", { className: "gap", textContent: "…" })
            : el(
                "li",
                {},
                el("span", { className: "box-word", textContent: "Box " }),
                amasserLayout.rangeText(b),
              ),
        ),
      );
      list.setAttribute("aria-label", `Boxes of group ${n}`);
      holder.replaceChildren(list);
    };

    const messages = (errs, label) =>
      errs.map((e) =>
        el("li", { textContent: e.line ? label + " " + e.line + ": " + e.message : e.message }),
      );

    // showForm checks the rows: the message of a group is next to the group,
    // and the preview of a group shows its boxes. It returns the layout text
    // to save, or null while a row has an error.
    const showForm = () => {
      const spec = readForm();
      const rows = [...groupsEl.children];
      const whole = spec.groups.length === 0 ? null : amasserLayout.compile(spec);
      const byLine = new Map();
      const rest = [];
      for (const e of (whole && whole.errors) || []) {
        if (e.line > 0) {
          byLine.set(e.line, e.message);
        } else {
          rest.push(e);
        }
      }
      let oldBad = false;
      rows.forEach((li, i) => {
        // The preview of a group does not need the other groups.
        // A group that the whole check refused for its box count is not made again.
        const tooMany = /more than \d+ boxes$/.test(byLine.get(i + 1) || "");
        const one = tooMany
          ? { errors: [{ message: byLine.get(i + 1) }] }
          : amasserLayout.compile({ v: 2, groups: [spec.groups[i]] });
        const errs = li.querySelector(".layout-errors");
        let message = byLine.get(i + 1) || (one.errors ? one.errors[0].message : "");
        const pre = spec.groups[i].prefix || "";
        if (!archivist() && (pre.length > 8 || !/^[A-Z0-9._-]*$/.test(pre))) {
          message = "the prefix is up to 8 of A-Z 0-9 . _ - for this Amasser";
          oldBad = true;
        }
        const sp = spec.groups[i].sep || "";
        if (!archivist() && (sp.length > 3 || !/^[A-Z0-9._-]*$/.test(sp))) {
          message = "the separator is up to 3 of A-Z 0-9 . _ - for this Amasser";
          oldBad = true;
        }
        if (
          !archivist() &&
          spec.groups[i].secondary &&
          spec.groups[i].secondary.kind === "letters"
        ) {
          message = "this Amasser takes numbers for the secondary index";
          oldBad = true;
        }
        const pr = spec.groups[i].primary;
        if (
          !archivist() &&
          pr.kind === "letters" &&
          typeof pr.to === "string" &&
          pr.from.length !== pr.to.length
        ) {
          message = "this Amasser needs letters of the same length at both ends";
          oldBad = true;
        }
        errs.replaceChildren(...(message ? [el("li", { textContent: message })] : []));
        li.querySelector(".group").toggleAttribute("data-invalid", Boolean(message));
        const sum = li.querySelector('[data-part="summary"]');
        if (one.boxes) {
          grid(sum, one.boxes, i + 1);
        } else {
          sum.replaceChildren();
        }
      });
      general.replaceChildren(...messages(rest, "Group"));
      preview.hidden = true;
      preview.replaceChildren();
      const total = $("amasser-layout-total");
      if (whole && whole.boxes) {
        const sm = amasserLayout.boxSummary(whole);
        total.textContent = `${plural(sm.boxes, "box", "boxes")} - ${plural(sm.slots, "slot", "slots")}`;
      } else {
        total.textContent = "";
      }
      if (spec.groups.length === 0 && !spec.blocked) {
        return "";
      }
      if (!whole || whole.errors || oldBad) {
        return null;
      }
      const out = JSON.stringify(spec);
      // The extension refuses a longer setting: say so, and do not send it.
      if (out.length > maxLayoutText) {
        general.replaceChildren(
          el("li", { textContent: "the layout is longer than " + maxLayoutText + " characters" }),
        );
        return null;
      }
      return out;
    };

    // showText checks the text area: JSON, the old text, or nothing.
    const showText = () => {
      areaErrors.replaceChildren();
      preview.replaceChildren();
      area.removeAttribute("aria-invalid");
      const v = area.value;
      general.replaceChildren();
      if (v.trim() === "") {
        preview.hidden = true;
        return "";
      }
      const r = amasserLayout.parseLayout(v);
      if (r.errors) {
        area.setAttribute("aria-invalid", "true");
        const label = amasserLayout.isJSON(v) ? "Group" : "Line";
        areaErrors.append(...messages(r.errors, label));
        preview.hidden = true;
        return null;
      }
      if (v.length > maxLayoutText) {
        area.setAttribute("aria-invalid", "true");
        areaErrors.append(
          el("li", { textContent: "the layout is longer than " + maxLayoutText + " characters" }),
        );
        return null;
      }
      return v;
    };

    const showMode = () => {
      const text1 = mode === "text";
      formEl.hidden = text1;
      textNote.hidden = !text1;
      $("amasser-layout-example").hidden = groupsEl.children.length > 0;
      if (text1) {
        const v = area.value;
        const r = v.trim() === "" ? null : amasserLayout.parseLayout(v);
        $("amasser-layout-note-text").textContent =
          r && r.errors
            ? (amasserLayout.isJSON(v)
                ? "This layout is JSON with an error"
                : "This layout has an error") +
              ", so the groups cannot be shown. Amasser keeps the layout that it has: fix the layout below."
            : "This layout is in the old text format. It still works. Convert it to groups to edit it here.";
        convert.hidden = !(r && r.boxes && !amasserLayout.isJSON(v));
        preview.hidden = !(r && r.boxes);
        if (r && r.boxes) {
          preview.replaceChildren(
            ...r.boxes.map((b) => el("li", { textContent: amasserLayout.describe(b) })),
          );
        }
        advanced.open = true;
      }
    };

    // The text area shows the layout as JSON while the groups are the layout.
    const mirror = (layoutText) => {
      if (layoutText === null) {
        return;
      }
      area.value = layoutText === "" ? "" : JSON.stringify(JSON.parse(layoutText), null, 2);
      areaErrors.replaceChildren();
      area.removeAttribute("aria-invalid");
    };

    let timer = 0;
    const save = () => {
      if (pendingShow) {
        run();
      }
      // A bad layout is not saved: the switch saves with the last good one.
      const layout = candidate === null ? savedLayout : candidate;
      saveSettings(archivist() ? { layout } : { layout, fillGaps: gaps.checked }).then((ans) => {
        // What the extension answers is what it keeps.
        const kept = ans && typeof ans.layout === "string" ? ans.layout : layout;
        savedLayout = kept;
        dispatchEvent(new CustomEvent("amasser-layout-saved", { detail: kept }));
        showError(null);
      }, showError);
    };
    const later = () => {
      clearTimeout(timer);
      timer = setTimeout(save, 600);
    };

    // changed runs after each edit of a row.
    // A big layout takes long to check: its edits wait for a pause in the typing.
    let lastMs = 0;
    let pendingShow = 0;
    const run = () => {
      clearTimeout(pendingShow);
      pendingShow = 0;
      const t0 = performance.now();
      candidate = showForm();
      mirror(candidate);
      showMode();
      lastMs = performance.now() - t0;
      later();
    };
    function changed() {
      if (lastMs > 30) {
        clearTimeout(pendingShow);
        pendingShow = setTimeout(run, 150);
      } else {
        run();
      }
    }

    groupsEl.addEventListener("input", changed);
    groupsEl.addEventListener("change", changed);
    for (const el1 of [groupsEl, formEl]) {
      el1.addEventListener("focusout", (e) => {
        if (!formEl.contains(e.relatedTarget)) {
          clearTimeout(timer);
          save();
        }
      });
    }
    $("amasser-group-add").addEventListener("click", () => {
      const li = groupRow({
        primary: { kind: "letters", from: "A" },
        capacity: 100,
        ...(archivist() ? { pad: false } : {}),
      });
      groupsEl.append(li);
      numberRows();
      changed();
      li.querySelector("input").focus();
    });
    $("amasser-layout-example").addEventListener("click", () => {
      load(example());
      changed();
      groupsEl.querySelector("input").focus();
    });
    convert.addEventListener("click", () => {
      const r = amasserLayout.textToLayout(area.value);
      if (!r.spec) {
        return;
      }
      mode = "form";
      load(r.spec);
      changed();
      groupsEl.querySelector("input").focus();
    });

    // The text area: JSON that is a layout goes into the rows; the old text
    // stays text.
    const fromArea = () => {
      const v = area.value;
      if (v.trim() === "" || (amasserLayout.isJSON(v) && !amasserLayout.parseLayout(v).errors)) {
        mode = "form";
        load(v.trim() === "" ? { v: 2, groups: [] } : JSON.parse(v));
        candidate = showForm();
        areaErrors.replaceChildren();
        area.removeAttribute("aria-invalid");
        showMode();
        return;
      }
      if (!amasserLayout.isJSON(v)) {
        mode = "text";
      }
      candidate = showText();
      showMode();
    };
    area.addEventListener("input", () => {
      fromArea();
      later();
    });
    area.addEventListener("blur", () => {
      clearTimeout(timer);
      save();
    });
    gaps.addEventListener("change", save);

    whenRead((s) => {
      const v = s.layout || "";
      savedLayout = v;
      gaps.checked = !!s.fillGaps;
      area.value = v;
      const r = v.trim() === "" ? null : amasserLayout.parseLayout(v);
      if (v.trim() === "") {
        mode = "form";
        load({ v: 2, groups: [] });
        candidate = "";
      } else if (r.boxes && amasserLayout.isJSON(v)) {
        mode = "form";
        load(r.spec);
        candidate = showForm();
        mirror(candidate);
      } else {
        // The old text, or a layout with an error: the text area keeps it.
        mode = "text";
        candidate = showText();
      }
      showMode();
      $("amasser-scan-section").hidden = false;
    });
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
          ask({ type: "CLONE_LINK", copyId: c.copyId, to: cloneTarget(text) }).then(() => {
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
            if (composing(e)) return;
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
    maskCode(code);
    maskCode($("scan-clone-code"));
    const box = $("scan-box");
    const mute = $("scan-mute");
    let cloneFor = null; // The queue item of the clone that waits for its original.
    const cloneQueue = []; // The clones that wait for the dialog, first in first out.
    let linkingFor = null; // The clone whose link is on its way.

    const mode = () => document.querySelector("input[name=scan-mode]:checked").value;
    const refreshQueue = () => refresh();
    addEventListener("amasser-scan-refresh", refreshQueue);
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

    // The words of a status. Only what the extension says: an owned deck is
    // "Registered", and its message (such as "Already filed at B215") is its own line.
    const label = {
      queued: "In queue",
      working: "Working",
      done: "Done",
      waiting: "Registered",
      owned: "Registered",
      yours: "Already yours",
      claimed: "Claimed by another user",
      invalid: "Not found",
      known: "Already in a collection: deck not identified",
      error: "Error",
      clone: "Clone",
      linked: "Already linked",
      filed: "Filed",
    };

    const stateWord = (it) => {
      if (it.clone === true && it.deckId) {
        return label.linked;
      }
      if (it.status === "error") {
        return it.message ? `Error: ${it.message}` : "Error";
      }
      return label[it.status] || it.status;
    };
    const busy = (it) => it.status === "queued" || it.status === "working";
    // The stage of a deck is small text under the status. It shows only while
    // the deck is in progress and the stage says more than the status: a finished
    // row says "Registered" once, and never "Done" after it.
    const stages = {
      registered: "Registered",
    };
    const stageWord = (it, state) => {
      const w = typeof it.stage === "string" ? stages[it.stage] : undefined;
      return w && busy(it) && w !== state ? w : "";
    };
    // A deck that waits for Decks to load it: the stage importing, or the status waiting
    // (after an edit). Its line has a turning hourglass.
    const importing = (it) => it.stage === "importing" || it.status === "waiting";
    // The name to show: only what the extension knows. A deck in progress has a quiet
    // placeholder, and any other deck without a name shows the location alone.
    const hasDeck = (it) => typeof it.deckId === "string" && UUID.test(it.deckId);
    const shownName = (it) =>
      caps.includes("scan-name") && typeof it.name === "string" ? it.name.trim() : "";
    // A message that only says what the row shows is left out.
    const echoes = (it) => {
      const m = String(it.message || "").trim();
      return (
        m === "" ||
        m === String(it.slot || "") ||
        /^already filed at\b/i.test(m) ||
        m === stateWord(it)
      );
    };

    // The buttons for all rows show only when a row can use them. The extension
    // may count them (retryable, dismissable); an older one does not.
    let items = [];
    let counts = {};
    // An Amasser with only "scan" has no Dismiss all and sends no name.
    const canDismissAll = () => caps.includes("scan-dismiss-all");
    // The name and the location of an item: never the hash or the code. An
    // Amasser without "scan-name" sends no name.
    const nameOf = (it) =>
      caps.includes("scan-name") && typeof it.name === "string" && it.name ? it.name : "Deck";
    const whereOf = (it) => (it.slot ? `Location ${it.slot}` : "No location");
    const slotOf = (it) => (it.slot ? String(it.slot) : "No location");
    let retryCount = 0;
    const updateBulk = () => {
      const retry =
        typeof counts.retryable === "number"
          ? counts.retryable
          : items.filter((i) => i.status === "error" || i.status === "known").length;
      const drop =
        typeof counts.dismissable === "number"
          ? counts.dismissable
          : items.filter((i) => !busy(i)).length;
      retryCount = retry;
      const dismiss = canDismissAll() && drop > 0;
      $("scan-retry-all").hidden = retry === 0;
      $("scan-dismiss-all").hidden = !dismiss;
      $("scan-bulk").hidden = retry === 0 && !dismiss && $("scan-assign").hidden;
    };

    // ---- the rows ----

    const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
    const X =
      '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18"></path></svg>';
    const PENCIL =
      '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 20h4L19 9l-4-4L4 16z"></path><path d="M13.5 6.5l4 4"></path></svg>';
    // The hourglass of mklv-ui comes in a template of the page; it turns by CSS.
    const hourglass = () => {
      const t = $("scan-hourglass");
      const span = el("span", { className: "scan-hourglass", ariaHidden: "true" });
      if (t) {
        span.append(t.content.cloneNode(true));
      }
      return span;
    };
    const iconButton = (act, label, svg, onClick) => {
      const b = el("button", { type: "button", className: `scan-icon scan-${act}` });
      b.dataset.act = act;
      b.setAttribute("aria-label", label);
      b.innerHTML = svg; // A fixed picture, no text of the extension.
      b.addEventListener("click", onClick);
      return b;
    };
    // The rows by id: a row stays the same element when the list moves, so a
    // repeat scan that goes to the top keeps its focus.
    const rows = new Map();
    const editing = new Set();
    const canEdit = (it) =>
      caps.includes("scan-edit-location") && !busy(it) && it.status !== "invalid";

    // The list, the newest first: by scannedAt when the extension gives it,
    // else the queue is oldest first and is turned round.
    // The array is oldest first, so turn it round first: the sort is stable, and
    // items with the same scannedAt (an older extension has 0 for all) keep the
    // newest-last order of the array.
    const at = (i) => (Number.isFinite(i.scannedAt) ? i.scannedAt : 0);
    const newestFirst = (list) => [...list].reverse().sort((x, y) => at(y) - at(x));

    const fill = (li, it, big) => {
      const name = nameOf(it);
      const kind = it.status === "claimed" ? "claimed" : it.status;
      li.className = `scan-item ${kind}${big ? " big" : ""}`;
      const title = el("div", { className: "scan-item-title" });
      if (canEdit(it)) {
        title.append(
          iconButton("edit", `Edit the location of ${name}`, PENCIL, () => startEdit(li, it, big)),
        );
      }
      title.append(el("span", { className: "slot", textContent: slotOf(it) }));
      const shown = shownName(it);
      if (shown) {
        title.append(
          el("span", { className: "dash", textContent: "—", ariaHidden: "true" }),
          el("span", { className: "name", textContent: shown }),
        );
      } else if (busy(it) || hasDeck(it)) {
        // A deck that is known by its id has a name to come while it is in
        // progress; after that the row says so instead of staying blank.
        title.append(
          el("span", { className: "dash", textContent: "—", ariaHidden: "true" }),
          el("span", {
            className: "name pending",
            textContent: busy(it) ? "Looking up the name…" : "Unnamed deck",
          }),
        );
      }
      const state = el("div", { className: "scan-item-state" });
      if (busy(it)) {
        state.append(el("span", { className: "scan-spin", ariaHidden: "true" }));
      }
      state.append(el("span", { className: "state", textContent: stateWord(it) }));
      const stage = importing(it) ? "" : stageWord(it, stateWord(it));
      if (stage) {
        state.append(el("span", { className: "stage", textContent: stage }));
      }
      if (importing(it)) {
        state.append(
          el("span", { className: "stage importing" }, hourglass(), "Importing deck to KF Cards"),
        );
      }
      if (it.message && it.status !== "error" && !echoes(it)) {
        state.append(el("span", { className: "message", textContent: String(it.message) }));
      }
      const actions = el("div", { className: "scan-item-actions" });
      if (it.status === "error" || it.status === "known") {
        const retry = el("button", {
          type: "button",
          className: "button small secondary",
          textContent: "Retry",
        });
        retry.dataset.act = "retry";
        retry.addEventListener("click", () =>
          ask({ type: "SCAN_RETRY", id: it.id }).catch(showError),
        );
        actions.append(retry);
      }
      // The deck on Decks, only for a deck that the extension names by a real id.
      if (hasDeck(it)) {
        const link = el("a", {
          className: "scan-kfc",
          href: `https://decks.keyforge.cards/d/${it.deckId}`,
          target: "_blank",
          rel: "noopener",
        });
        link.dataset.act = "open";
        link.setAttribute("aria-label", "Open the deck on Decks");
        link.append(
          el("img", {
            src: $("scan-app").dataset.kfcIcon || "/favicon.svg",
            alt: "",
            width: 20,
            height: 20,
          }),
        );
        actions.append(link);
      }
      if (!busy(it)) {
        actions.append(
          iconButton("dismiss", `Dismiss ${name}`, X, () =>
            ask({ type: "SCAN_DISMISS", id: it.id }).then(refresh, showError),
          ),
        );
      }
      li.replaceChildren(el("div", { className: "scan-item-main" }, title, state), actions);
    };

    // A click on the pencil: the location turns into a field. Enter saves, Escape
    // and leaving the field cancel. The answer of the extension says when the
    // text is not good, and the field stays for the person to mend it.
    let moving = false;
    const startEdit = (li, it, big) => {
      const name = nameOf(it);
      editing.add(it.id);
      const title = li.querySelector(".scan-item-title");
      const input = el("input", {
        type: "text",
        className: "scan-loc",
        value: it.slot ? String(it.slot) : "",
        autocomplete: "off",
        spellcheck: false,
      });
      input.setAttribute("aria-label", `Location of ${name}`);
      const note = el("span", { className: "scan-loc-note", role: "alert" });
      note.id = `scan-loc-note-${it.id}`;
      note.hidden = true;
      input.setAttribute("aria-describedby", note.id);
      title.querySelector("[data-act=edit]").hidden = true;
      title.querySelector(".slot").replaceWith(input);
      li.querySelector(".scan-item-main").append(note);
      let finished = false;
      let saving = false;
      const close = (focusPencil) => {
        finished = true;
        editing.delete(it.id);
        const now = items.find((i) => i.id === it.id) || it;
        // The list may have changed while the field was open: the big row is the
        // first row now, not the one of the start, and the next render rebuilds this row.
        fill(li, now, li === queue.firstElementChild);
        delete li.dataset.fp;
        render(items);
        if (focusPencil) {
          li.querySelector("[data-act=edit]")?.focus();
        }
      };
      const problem = (t) => {
        if ([...t].length > 32) {
          return "Use 32 characters or fewer.";
        }
        if (
          /[\u0000-\u001f\u007f-\u009f\u200b-\u200f\u2028\u2029\u202a-\u202e\u2066-\u2069\ufeff]/.test(
            t,
          )
        ) {
          return "Remove the hidden or control characters.";
        }
        return "";
      };
      const fail = (message) => {
        note.textContent = message;
        note.hidden = false;
        input.setAttribute("aria-invalid", "true");
        input.focus();
      };
      const save = async () => {
        if (saving) {
          return;
        }
        const text = input.value.trim();
        const why = problem(text);
        if (why) {
          fail(why);
          return;
        }
        saving = true;
        try {
          const r = await ask({ type: "SCAN_SET_LOCATION", id: it.id, text });
          if (r && r.ok === true) {
            const mine = items.find((i) => i.id === it.id);
            if (mine) {
              mine.slot = typeof r.slot === "string" && r.slot ? r.slot : text || null;
            }
            close(true);
            refresh();
          } else {
            const e = r && r.error;
            fail(typeof e === "string" ? e : (e && e.message) || "The location was not saved.");
          }
        } catch (err) {
          fail(String((err && err.message) || err));
        } finally {
          saving = false;
        }
      };
      input.addEventListener("input", () => {
        note.hidden = true;
        input.removeAttribute("aria-invalid");
      });
      input.addEventListener("keydown", (e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          if (composing(e)) {
            return;
          }
          save();
        } else if (e.key === "Escape") {
          e.preventDefault();
          e.stopPropagation();
          close(true);
        }
      });
      input.addEventListener("blur", () => {
        // Leaving the field drops the change. A save on its way is not dropped.
        // A render that moves rows fires a blur that is not the person's.
        if (!finished && !saving && !moving) {
          close(false);
        }
      });
      input.focus();
      input.select();
    };

    // The top row flashes when a deck is scanned: a new scan, or a repeat that moves to
    // the top. It follows the scannedAt of the top row, so a re-render does not flash
    // again and a dismissed top row does not flash the one below it.
    let rendered = false;
    let topAt = 0;
    let topId = "";
    let topCount = 0;
    let flashTimer = 0;
    let flashed = null;
    const flash = (li) => {
      clearTimeout(flashTimer);
      flashed?.removeAttribute("data-flash");
      flashed = li;
      li.removeAttribute("data-flash");
      void li.offsetWidth; // Restart the animation.
      li.setAttribute("data-flash", "");
      flashTimer = setTimeout(() => li.removeAttribute("data-flash"), 3000);
    };
    const flashTop = (top, count) => {
      const at = Number.isFinite(top.scannedAt) && top.scannedAt > 0 ? top.scannedAt : null;
      const fresh = at !== null ? at > topAt : top.id !== topId && count >= topCount;
      const li = rows.get(top.id);
      if (rendered && fresh && li) {
        flash(li);
      }
      topAt = at === null ? 0 : at;
      topId = top.id;
      topCount = count;
    };

    const render = (list) => {
      items = list;
      updateBulk();
      const sorted = newestFirst(list);
      const active = document.activeElement;
      const seen = new Set(sorted.map((it) => it.id));
      // Rows that are gone go first, so that the order below walks only live rows.
      for (const [id, li] of rows) {
        if (!seen.has(id)) {
          li.remove();
          rows.delete(id);
          editing.delete(id);
        }
      }
      const kept =
        active && active.dataset && active.dataset.act && active.closest("li")
          ? { id: active.closest("li").dataset.id, act: active.dataset.act }
          : null;
      moving = true;
      let cursor = queue.firstElementChild;
      sorted.forEach((it, i) => {
        let li = rows.get(it.id);
        if (!li) {
          li = el("li");
          li.dataset.id = it.id;
          rows.set(it.id, li);
        }
        const fp = JSON.stringify([
          it.status,
          it.stage,
          it.slot,
          it.name,
          it.deckId,
          it.message,
          it.clone,
          i === 0,
          canEdit(it),
        ]);
        if (li.dataset.fp !== fp && !editing.has(it.id)) {
          // A rebuilt row keeps the focus on the same kind of control.
          const act = li.contains(active) && active.dataset ? active.dataset.act : "";
          fill(li, it, i === 0);
          li.dataset.fp = fp;
          if (act) {
            li.querySelector(`[data-act="${act}"]`)?.focus();
          }
        }
        // A row that is being edited never moves: the others move around it, and a
        // move would take the focus from its field.
        if (li === cursor) {
          cursor = cursor.nextElementSibling;
        } else if (!editing.has(it.id)) {
          queue.insertBefore(li, cursor);
        }
      });
      moving = false;
      if (sorted.length > 0) {
        flashTop(sorted[0], sorted.length);
      } else {
        topAt = 0;
        topId = "";
        topCount = 0;
      }
      rendered = true;
      // A row that moved, or was rebuilt, may have lost the focus with the move.
      if (kept && (document.activeElement === document.body || !document.activeElement)) {
        rows.get(kept.id)?.querySelector(`[data-act="${kept.act}"]`)?.focus();
      } else if (active && active.isConnected && document.activeElement !== active) {
        active.focus();
      }
    };

    const renderStatus = (s) => {
      counts = s;
      updateBulk();
      const banner = $("scan-banner");
      banner.textContent = s.banner || "";
      banner.hidden = !s.banner;
      const eta = s.etaMs ? ` (about ${Math.ceil(s.etaMs / 1000)} s)` : "";
      statusLine.textContent = s.left ? `${s.left} deck${s.left === 1 ? "" : "s"} left${eta}` : "";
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
      nolayout.hidden = !(layoutBlank && (archivist() ? arch.enabled : fileAway.checked));
    };
    fileAway.addEventListener("change", showNoLayout);
    addEventListener("amasser-archivist", showNoLayout);
    // The layout editor is on the same page: the hint and the box picker follow
    // the layout that it saves.
    const useLayout = (layout) => {
      layoutBlank = (layout || "").trim() === "";
      showNoLayout();
      const keep = box.value;
      box.replaceChildren(box.firstElementChild);
      const r = layoutLib.parseLayout(layout || "");
      for (const b of r.boxes || []) {
        if (b.reserved) {
          box.append(el("option", { value: b.id, textContent: `${b.id} (reserved)` }));
        }
      }
      box.value = [...box.options].some((o) => o.value === keep) ? keep : "";
    };
    whenRead((s) => useLayout(s.layout));
    addEventListener("amasser-layout-saved", (e) => useLayout(e.detail));

    const showClone = (item) => {
      cloneFor = item;
      $("scan-clone-text").textContent =
        `This is a clone (${nameOf(item)}, ${whereOf(item)}). ` +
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
      // With the Archivist the extension decides the location: the code is all it gets.
      const req = { type: "SCAN", text };
      if (!archivist()) {
        req.opts = { mode: mode(), fileAway: $("scan-file").checked };
        if (box.value) {
          req.opts.reservedBox = box.value;
        }
      }
      return ask(req).then(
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
      submit(codeToSend(text)).then(() => code.focus());
    };
    $("scan-add").addEventListener("click", add);
    code.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        if (composing(e)) return;
        add();
      }
    });

    $("scan-retry-all").addEventListener("click", () =>
      ask({ type: "SCAN_RETRY_ALL" }).catch(showError),
    );
    const dismissAll = () => ask({ type: "SCAN_DISMISS_ALL" }).then(refresh, showError);
    // Dismiss all also removes the failed scans, and their codes go with them:
    // with failed scans the person confirms first, or retries them instead.
    const confirmDlg = $("scan-dismiss-dialog");
    $("scan-dismiss-all").addEventListener("click", () => {
      if (retryCount === 0) {
        dismissAll();
        return;
      }
      $("scan-dismiss-text").textContent =
        `${retryCount} failed scan${retryCount === 1 ? "" : "s"} will lose ${retryCount === 1 ? "its code" : "their codes"}. ` +
        "Retry all starts them again instead.";
      // showModal gives the focus back to this button when the dialog closes.
      confirmDlg.showModal();
      $("scan-dismiss-cancel").focus();
    });
    // Cancel and Escape give the focus back to the button that asked, if it still shows.
    confirmDlg.addEventListener("close", () => {
      if (!$("scan-dismiss-all").hidden) $("scan-dismiss-all").focus();
    });
    $("scan-dismiss-cancel").addEventListener("click", () => confirmDlg.close());
    $("scan-dismiss-retry").addEventListener("click", () => {
      confirmDlg.close();
      ask({ type: "SCAN_RETRY_ALL" }).catch(showError);
    });
    $("scan-dismiss-yes").addEventListener("click", () => {
      confirmDlg.close();
      dismissAll();
    });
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
          return ask({ type: "CLONE_LINK", copyId: target.copyId, to: cloneTarget(text) });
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
        if (composing(e)) return;
        $("scan-clone-link").click();
      }
    });

    // The camera starts only after a click. camera.js picks the reader (the
    // built-in one or the enhanced one), sets the camera up and reads the
    // frames; here a code goes to the queue, or to the clone dialog.
    const video = $("scan-video");
    const note = $("scan-camera-note");
    const focusHint = $("scan-focus-hint");
    const urlsOf = () => ({
      script: $("scan-app").dataset.zxingJs,
      wasm: $("scan-app").dataset.zxingWasm,
      timeoutMs: $("scan-app").dataset.zxingTimeout,
    });
    let session = null;
    const lastSeen = new Map();
    let starting = false;
    let startAbort = null;
    const stopCamera = () => {
      // A start that is still loading ends too.
      startAbort?.abort();
      lastSeen.clear();
      const stage = $("scan-stage");
      const hadFocus = stage.contains(document.activeElement);
      session?.stop();
      session = null;
      stage.hidden = true;
      focusHint.hidden = true;
      note.hidden = true;
      $("scan-camera").hidden = false;
      if (hadFocus) {
        $("scan-camera").focus();
      }
    };
    const handle = (codes) => {
      const now = Date.now();
      for (const [k, t] of lastSeen) {
        if (now - t > 3000) {
          lastSeen.delete(k);
        }
      }
      for (const code of codes) {
        if (!session) {
          break;
        }
        if (now - (lastSeen.get(code) || 0) > 3000) {
          if (cloneFor && linkingFor === cloneFor) {
            // A link is on its way: this read is not for it, and not for the next clone.
          } else if (cloneFor) {
            // The clone dialog is open: this is the original, not a new scan.
            $("scan-clone-code").value = code;
            $("scan-clone-link").click();
          } else {
            submit(code);
          }
        }
        lastSeen.set(code, now);
      }
    };
    $("scan-camera-stop").addEventListener("click", stopCamera);
    $("scan-camera").addEventListener("click", async () => {
      // A click on the tile while it loads cancels the start.
      if (starting) {
        startAbort?.abort();
        return;
      }
      // One stream at a time: a second start would orphan the first.
      if (session) {
        return;
      }
      note.hidden = true;
      if (!navigator.mediaDevices) {
        note.textContent =
          "This browser cannot use the camera. Type the code, or use a USB scanner.";
        note.hidden = false;
        return;
      }
      starting = true;
      startAbort = new AbortController();
      const abort = startAbort;
      // The tile shows a spinner and "Loading the camera" in place of the icon and
      // the label, from the click until the video plays: nothing moves.
      const tile = $("scan-camera");
      tile.classList.add("busy");
      tile.setAttribute("aria-busy", "true");
      try {
        const s = await globalThis.scanCamera.open({
          video,
          urls: urlsOf(),
          signal: abort.signal,
          // A track that ends (the camera is taken, unplugged) ends the scan.
          onEnded: stopCamera,
        });
        if (abort.signal.aborted) {
          s.stop();
          return;
        }
        if (s.ended) {
          // The camera was taken or unplugged while it started.
          s.stop();
          stopCamera();
          note.textContent = "The camera stopped. Start it again.";
          note.hidden = false;
          return;
        }
        if (document.hidden) {
          s.stop();
          note.hidden = true;
          return;
        }
        session = s;
        $("scan-stage").hidden = false;
        $("scan-camera").hidden = true;
        // Which reader reads: for the checks of the page only.
        video.dataset.reader = s.name;
        note.hidden = true;
        focusHint.hidden = !s.canFocus;
        $("scan-camera-stop").focus();
        s.run(handle);
      } catch (err) {
        // Only a cancel by the person is quiet: a camera that another app holds
        // also rejects with AbortError (Firefox), and that says why. Look before
        // stopCamera, which aborts too.
        const cancelled = abort.signal.aborted;
        stopCamera();
        if (cancelled) {
          return;
        }
        note.textContent = "The camera did not start: " + String(err.message || err);
        note.hidden = false;
      } finally {
        starting = false;
        startAbort = null;
        tile.classList.remove("busy");
        tile.removeAttribute("aria-busy");
      }
    });
    // A hidden tab or a closed page must not keep the camera on.
    document.addEventListener("visibilitychange", () => {
      if (document.hidden && session) {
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

  // ---- the Archivist settings ----

  const initArchivist = () => {
    if (!archivist()) {
      // Without the Archivist the old controls are the settings.
      $("scan-archivist-body").hidden = false;
      return;
    }
    const enable = $("scan-enable");
    const body = $("scan-archivist-body");
    const assign = $("scan-assign");
    const noSlots = $("scan-noslots");
    $("scan-h-options").textContent = "Archivist settings";
    for (const id of ["scan-archivist-intro", "scan-archivist"]) {
      $(id).hidden = false;
    }
    $("scan-legacy").hidden = true;
    $("amasser-fillgaps-row").hidden = true;

    const radio = (name, value) => {
      for (const r of document.querySelectorAll(`input[name=scan-${name}]`)) {
        r.checked = r.value === value;
      }
    };
    const showEnabled = () => {
      body.hidden = !arch.enabled;
      // The options stay in view and are locked while the Archivist is off.
      $("scan-archivist-opts").disabled = !arch.enabled;
      showWarnings();
      dispatchEvent(new CustomEvent("amasser-archivist"));
    };

    // The state: the examples of the fill choices, no slots left, the decks that wait for one.
    let st = {};
    const showWarnings = () => {
      const low = arch.enabled && st.scanNoSlots === true;
      noSlots.hidden = !low;
      // The status line is always there, so that a screen reader hears its text change.
      $("scan-noslots-status").textContent = low
        ? "No more locations are available for the Archivist."
        : "";
      const backlog = Number(st.scanBacklog) || 0;
      assign.hidden = !(arch.enabled && backlog > 0);
      // The heading row shows its buttons when one of them does.
      $("scan-bulk").hidden =
        assign.hidden && $("scan-retry-all").hidden && $("scan-dismiss-all").hidden;
    };
    const exText = (id, v) => {
      $(id).textContent = typeof v === "string" && v ? ` (${v})` : "";
    };
    const takeState = (next) => {
      st = { ...st, ...next };
      const ex = st.scanFillExamples || {};
      exText("scan-fill-lowest", ex.lowest);
      exText("scan-fill-last", ex.last);
      showWarnings();
    };
    let seq = 0;
    const load = () => {
      const n = ++seq;
      return ask({ type: "GET_STATE" }).then(
        (r) => {
          if (n === seq) {
            takeState(r);
          }
        },
        () => {},
      );
    };

    const note = $("scan-settings-retry");
    $("scan-settings-retry-btn").addEventListener("click", () => {
      dispatchEvent(new CustomEvent("amasser-settings-retry"));
    });
    let readOk = false;
    whenRead(
      (s) => {
        readOk = true;
        note.hidden = true;
        // A store without "enabled" is on when a layout exists (new users: off).
        arch.enabled = typeof s.enabled === "boolean" ? s.enabled : (s.layout || "").trim() !== "";
        enable.checked = arch.enabled;
        radio("rescan", s.rescan === "assign" ? "assign" : "keep");
        radio("fill", s.fill === "last" ? "last" : "lowest");
        showEnabled();
      },
      (err) => {
        note.hidden = false;
        showError(err);
      },
    );
    load();

    addEventListener("amasser-layout-saved", load);
    enable.addEventListener("change", () => {
      arch.enabled = enable.checked;
      showEnabled();
      saveSettings({ enabled: arch.enabled }).then(() => {
        showError(null);
        load();
      }, showError);
    });
    for (const name of ["rescan", "fill"]) {
      for (const r of document.querySelectorAll(`input[name=scan-${name}]`)) {
        r.addEventListener("change", () => {
          if (r.checked) {
            saveSettings({ [name]: r.value }).then(() => {
              showError(null);
              load();
            }, showError);
          }
        });
      }
    }
    assign.addEventListener("click", () => {
      assign.disabled = true;
      ask({ type: "SCAN_ASSIGN" })
        .then((r) => {
          const n = r && Number(r.assigned);
          const msg = $("scan-assign-msg");
          const text = n
            ? `Assigned a location to ${n} deck${n === 1 ? "" : "s"}.`
            : "No deck got a location.";
          // Clear first, so that the same text is announced again.
          msg.textContent = "";
          setTimeout(() => {
            msg.textContent = text;
          }, 50);
          showError(null);
        }, showError)
        .finally(() => {
          assign.disabled = false;
          load();
          dispatchEvent(new CustomEvent("amasser-scan-refresh"));
        });
    });
    onChange((status) => {
      // A read of the settings that failed is tried again with the next change.
      if (!readOk) {
        dispatchEvent(new CustomEvent("amasser-settings-retry"));
      }
      if ("scanNoSlots" in status || "scanBacklog" in status || "scanFillExamples" in status) {
        takeState(status);
      } else {
        load();
      }
    });
  };

  // ---- the Master Vault status at the top of the section ----

  const initMV = () => {
    const box = $("scan-mv-actions");
    const button = (text, secondary, onClick) => {
      const b = el("button", {
        type: "button",
        className: secondary ? "button small secondary" : "button small",
        textContent: text,
      });
      b.addEventListener("click", onClick);
      return b;
    };
    // What the line shows now. It is rebuilt only when this changes, so a button
    // keeps its focus and a screen reader hears nothing new.
    let boxKey = "";
    const text = $("scan-mv-text");
    const lookFor = 8000;
    let lookAt = Date.now();
    // The line says which Master Vault account gets the decks. A scan registers to
    // the account behind the cookie of keyforgegame.com now, not to one of the
    // accounts in the list: only the extension knows it (scanAccount,
    // scanAccountState). An old extension does not say, so the list stands in.
    // It returns {name, action, loading}. With a name the line reads "MV account:
    // name". While the extension looks, a spinner follows the label. Without an
    // account there is no label: only the button that fixes it.
    const view = (st) => {
      const mv = (st.accounts || []).filter((a) => a.site === "mv");
      const denied = Boolean(st.access) && st.access.mv !== true;
      const name = acct.scanAccount && (acct.scanAccount.name || acct.scanAccount.id);
      // The account state of the extension says what the scan will do now, so it
      // goes first; the access of the state list is for an extension without it.
      if (acct.scanAccountState === "no-access") {
        return { name: "", action: "allow" };
      }
      if (acct.scanAccountState === "signed-out") {
        return { name: "", action: "signin" };
      }
      if (acct.scanAccountState === "ok" && name) {
        return { name: String(name), action: "" };
      }
      if (denied) {
        return { name: "", action: "allow" };
      }
      // The extension is looking (or the state is not here yet): a spinner for a
      // few seconds, and then the line gives up and shows what it knows.
      if ((!state || acct.scanAccountState === "unknown") && Date.now() - lookAt < lookFor) {
        return { name: "", action: "", loading: true };
      }
      if (!state) {
        return { name: "", action: "" };
      }
      const out = mv.filter((a) => a.signedOut);
      if (mv.length === 0 || out.length > 0) {
        return { name: "", action: "signin" };
      }
      return { name: mv.map((a) => a.username || a.id).join(", "), action: "" };
    };
    const render = (st) => {
      const v = view(st);
      const key = JSON.stringify([v.name, v.action, Boolean(v.loading)]);
      if (key === boxKey) {
        return;
      }
      boxKey = key;
      if (v.name) {
        text.replaceChildren(
          el("strong", { textContent: "MV account:" }),
          " ",
          el("span", { className: "scan-mv-name", textContent: v.name }),
        );
      } else if (v.loading) {
        const spin = el("span", { className: "scan-spin", ariaHidden: "true" });
        text.replaceChildren(
          el("strong", { textContent: "MV account:" }),
          " ",
          spin,
          el("span", { className: "mk-sr", textContent: "Looking up the account" }),
        );
      } else {
        text.replaceChildren();
      }
      const kids = [];
      if (v.action === "signin") {
        kids.push(
          button("Sign in to Master Vault", false, () =>
            window.open("https://www.keyforgegame.com/my-decks", "_blank", "noopener"),
          ),
        );
      }
      // The extension opens its own page for the grant: only a click there can grant it.
      if (v.action === "allow") {
        const allow = button("Allow Master Vault access", false, () =>
          ask({ type: "ALLOW_SITE", site: "mv" }).catch(showError),
        );
        kids.push(allow);
      }
      box.replaceChildren(...kids);
    };

    // The answers come back in any order. Each ask has a number, and an answer
    // older than what is shown is dropped. The account fields are in the state,
    // in the answer of the refresh and in each change; the state is the rest.
    let seq = 0;
    let state = null;
    let stateSeq = 0;
    let acct = {};
    let acctSeq = 0;
    let acctAt = 0;
    const paint = () => render(state || {});
    setTimeout(paint, lookFor + 100);
    const acctOf = (r) =>
      r && "scanAccountState" in r
        ? { scanAccount: r.scanAccount || null, scanAccountState: r.scanAccountState }
        : null;
    const takeAccount = (r, n) => {
      const a = acctOf(r);
      if (!a) {
        return false;
      }
      // scanAccountAt is when the extension looked (0 before the first look, and
      // missing in an older extension). With it on both sides, the later look wins,
      // whatever the order of the answers; without it, the order of asking counts.
      const at = Number(r.scanAccountAt) || 0;
      const fresh = at && acctAt ? at >= acctAt : n >= acctSeq;
      if (fresh) {
        if (a.scanAccountState === "unknown" && acct.scanAccountState !== "unknown") {
          lookAt = Date.now();
          setTimeout(paint, lookFor + 100);
        }
        acct = a;
        acctSeq = Math.max(acctSeq, n);
        acctAt = at || acctAt;
        paint();
      }
      return true;
    };
    const takeState = (st, n) => {
      if (n < stateSeq) {
        return;
      }
      stateSeq = n;
      state = st;
      takeAccount(st, n);
      paint();
    };
    const load = () => {
      const n = ++seq;
      return ask({ type: "GET_STATE" }).then(
        (st) => takeState(st, n),
        () => {},
      );
    };
    // The grant and the sign-in happen in other tabs: on return the extension
    // looks at the account again (capability scan-account) and the state is read.
    // A return fires focus and visibilitychange together: one look is enough.
    let busy = false;
    let lastRun = 0;
    const again = async () => {
      if (busy || Date.now() - lastRun < 1000) {
        return;
      }
      busy = true;
      lastRun = Date.now();
      try {
        if (caps.includes("scan-account")) {
          const n = ++seq;
          await ask({ type: "SCAN_REFRESH_ACCOUNT" }).then(
            (r) => takeAccount(r, n),
            () => {},
          );
        }
        await load();
      } finally {
        busy = false;
      }
    };
    load();
    addEventListener("focus", again);
    document.addEventListener("visibilitychange", () => {
      if (!document.hidden) {
        again();
      }
    });
    onChange((status) => {
      if (!takeAccount(status, ++seq)) {
        load();
      }
    });
  };

  // The scan page needs the capability "scan". Without it the page says why:
  // no extension, or an Amasser before 2.5. The sync page has none of these
  // elements, so nothing here runs on it.
  const app = $("scan-app");
  if (!app) {
    return;
  }
  // The capabilities of the extension (HELLO): scan-name, scan-dismiss-all.
  let caps = [];
  Promise.all([bridge.found, capabilities]).then(([version, list]) => {
    caps = list;
    const missing = $("scan-missing");
    if (!caps.includes("scan")) {
      const text = version
        ? "Scanning needs Amasser 2.5 or later. Your browser updates extensions on its own within a day."
        : "Scanning needs the Amasser extension.";
      missing.replaceChildren(
        el("p", { textContent: text }),
        el("a", { href: "/", className: "button", textContent: "Get Amasser" }),
      );
      return;
    }
    missing.hidden = true;
    initLayout();
    initClones();
    initScan();
    initMV();
    initArchivist();
    app.hidden = false;
    // The old refile link (/scan?refile=1) comes to type the code of a clone.
    if (new URLSearchParams(location.search).has("refile")) {
      $("scan-code").focus();
    }
  });
})();
