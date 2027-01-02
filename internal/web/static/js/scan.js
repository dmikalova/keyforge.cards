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
  const example = () => ({
    v: 2,
    groups: [
      {
        primary: { kind: "letters", from: "A", to: "A" },
        secondary: { from: 1, to: 2 },
        capacity: 100,
        perBox: { A1: 60 },
      },
      {
        primary: { kind: "letters", from: "B", to: "B" },
        secondary: { from: 3, to: 4 },
        capacity: 100,
      },
      {
        primary: { kind: "letters", from: "C", to: "C" },
        secondary: { from: 1, to: 5 },
        capacity: 100,
      },
      {
        primary: { kind: "letters", from: "D", to: "D" },
        secondary: { from: 1, to: 6 },
        capacity: 100,
      },
      {
        primary: { kind: "letters", from: "E", to: "E" },
        secondary: { from: 1, to: 6 },
        capacity: 100,
      },
    ],
  });

  // The setting holds at most 20000 characters.
  const maxLayoutText = 20000;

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
    const blockedEl = $("amasser-blocked");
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
    const field = (label, input, extra) => {
      const id = "lay" + ++uid;
      input.id = id;
      return el(
        "div",
        { className: "fld" + (extra ? " " + extra : "") },
        el("label", { htmlFor: id, textContent: label }),
        input,
      );
    };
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

    // readGroup makes the spec of one row. A field that is empty or not a
    // number becomes NaN: the check says so next to the row.
    const kindOfEnds = (a, b) => {
      const one = (v) => {
        const t = v.trim().toUpperCase();
        return /^[A-Z]+$/.test(t) ? "letters" : /^\d+$/.test(t) ? "numbers" : "";
      };
      const k = one(a);
      // An empty end stands for the default end of the kind.
      return k !== "" && (b.trim() === "" || k === one(b)) ? k : null;
    };

    // The box ids of a group, without its own capacities: the ids that a typed
    // box id can name. A typed id is kept as typed when it is one of them, or when
    // it is the same but for case (the matching folds case); else it stays as typed.
    const boxIdsOf = (g) => {
      const { perBox, ...rest } = g;
      const r = amasserLayout.compile({ v: 2, groups: [rest] });
      return r.boxes ? r.boxes.map((b) => b.id) : [];
    };
    const canon = (ids, typed) => {
      if (ids.includes(typed)) {
        return typed;
      }
      const f = amasserLayout.fold(typed);
      return ids.find((i) => amasserLayout.fold(i) === f) ?? typed;
    };

    const readGroup = (li) => {
      const q = (name) => li.querySelector(`[data-f="${name}"]`);
      const upper = (name) => q(name).value.trim().toUpperCase();
      const g = {};
      // The prefix is any text, exactly as typed.
      // An extension without the Archivist takes only A-Z 0-9 . _ - in a prefix.
      const prefix = archivist()
        ? amasserLayout.cleanPrefix(q("prefix").value)
        : q("prefix").value.trim().toUpperCase();
      if (prefix) {
        g.prefix = prefix;
      }
      const zeros = (name) => (q(name).value.trim() === "" ? undefined : num(q(name).value));
      // The kind comes from the two ends: letters at both, or numbers at both.
      // Anything else has no kind, and the check says so next to the row.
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
        const z = zeros("zeros");
        if (z !== undefined && z !== 0) {
          g.primary.leadingZeros = z;
        }
      } else {
        // No kind: both ends must be letters or both numbers. The check says so.
        g.primary = { kind: "", from: upper("from") };
        if (given("to")) {
          g.primary.to = upper("to");
        }
      }
      if (q("second").checked) {
        g.secondary = { from: num(q("sfrom").value) };
        if (given("sto")) {
          g.secondary.to = num(q("sto").value);
        } else if (!archivist() && Number.isInteger(g.secondary.from)) {
          g.secondary.to = Number(amasserLayout.defaultTo(g.secondary.from, "numbers"));
        }
        const z = zeros("szeros");
        if (z !== undefined && z !== 0) {
          g.secondary.leadingZeros = z;
        }
      }
      const sep = upper("sep");
      if (sep) {
        g.sep = sep;
      }
      // The editor has no suffix field. A layout that has one keeps it.
      if (li.dataset.suffix) {
        g.suffix = li.dataset.suffix;
      }
      g.capacity = num(q("capacity").value);
      const perBox = {};
      let twice = "";
      const typedRows = [...li.querySelectorAll(".entries li")].filter(
        (row) => row.querySelector('[data-f="pid"]').value !== "",
      );
      const ids = typedRows.length > 0 ? boxIdsOf(g) : [];
      for (const row of typedRows) {
        const id = canon(ids, row.querySelector('[data-f="pid"]').value);
        {
          if (id in perBox) {
            twice ||= id;
          }
          perBox[id] = num(row.querySelector('[data-f="pcap"]').value);
        }
      }
      if (twice) {
        Object.defineProperty(g, "twice", { value: twice });
      }
      if (Object.keys(perBox).length > 0) {
        g.perBox = perBox;
      }
      if (q("reserved").checked) {
        g.reserved = true;
      }
      return g;
    };

    const readForm = () => {
      const spec = { v: 2, groups: [...groupsEl.children].map(readGroup) };
      let every = null;
      const allIds = () => (every ||= spec.groups.flatMap((g) => boxIdsOf(g)));
      // The rows as they are, for the message of each row; an empty row is no range.
      const raw = [...blockedEl.children].map((row) => ({
        box: canon(allIds(), row.querySelector('[data-f="box"]').value),
        from: num(row.querySelector('[data-f="bfrom"]').value),
        to: num(row.querySelector('[data-f="bto"]').value),
      }));
      const blocked = raw.filter((r) => r.box || !Number.isNaN(r.from) || !Number.isNaN(r.to));
      if (blocked.length > 0) {
        spec.blocked = blocked;
      }
      Object.defineProperty(spec, "raw", { value: raw });
      return spec;
    };

    const set = (el1, name, value) => {
      el1.querySelector(`[data-f="${name}"]`).value = value === undefined ? "" : String(value);
    };

    const entryRow = (id, cap, list) => {
      const li = el(
        "li",
        { className: "entry" },
        field("Box", text(), "narrow"),
        field("Capacity", text({ inputMode: "numeric", maxLength: 5 }), "narrow"),
      );
      const inputs = li.querySelectorAll("input");
      inputs[0].dataset.f = "pid";
      inputs[1].dataset.f = "pcap";
      inputs[0].value = id;
      inputs[1].value = cap;
      li.append(
        small("Remove", () => {
          const next = li.nextElementSibling || li.previousElementSibling;
          li.remove();
          changed();
          (next ? next.querySelector("input") : list.parentElement.nextElementSibling).focus();
        }),
      );
      return li;
    };

    const groupRow = (g) => {
      const li = el("li", { className: "group-row" });
      const fs1 = el("div", { className: "group", role: "group" });
      const legend = el("h4", { className: "group-title", textContent: "Group" });
      legend.id = "lay" + ++uid;
      fs1.setAttribute("aria-labelledby", legend.id);
      const prefix = text(
        archivist()
          ? { maxLength: 32, placeholder: "none", autocapitalize: "off" }
          : { maxLength: 8, placeholder: "none" },
      );
      const from = text({ maxLength: 8 });
      const to = text({ maxLength: 8 });
      const zeros = text({ inputMode: "numeric", maxLength: 1, placeholder: "0" });
      const sep = text({ maxLength: 3, placeholder: "none" });
      const second = el("input", { type: "checkbox" });
      const sfrom = text({ inputMode: "numeric", maxLength: 6 });
      const sto = text({ inputMode: "numeric", maxLength: 6 });
      const szeros = text({ inputMode: "numeric", maxLength: 1, placeholder: "0" });
      const capacity = text({ inputMode: "numeric", maxLength: 5 });
      const reserved = el("input", { type: "checkbox" });
      for (const [name, input] of Object.entries({
        sep,
        prefix,
        from,
        to,
        zeros,
        second,
        sfrom,
        sto,
        szeros,
        capacity,
        reserved,
      })) {
        input.dataset.f = name;
      }
      const secondId = "lay" + ++uid;
      second.id = secondId;
      const reservedId = "lay" + ++uid;
      reserved.id = reservedId;
      const secondFields = el(
        "div",
        { className: "fields" },
        field("Second number from", sfrom, "narrow"),
        field("To", sto, "narrow"),
        field("Leading zeros", szeros, "narrow"),
      );
      const entries = el("ul", { className: "entries" });
      const errs = el("ul", { className: "layout-errors", role: "status" });
      errs.id = "lay" + ++uid;
      fs1.setAttribute("aria-describedby", errs.id);
      const sum = el("div", { className: "group-summary" });
      sum.dataset.part = "summary";
      fs1.append(
        legend,
        el(
          "div",
          { className: "fields" },
          field("Prefix", prefix, "narrow"),
          ...(archivist()
            ? []
            : [
                el("p", {
                  className: "hint",
                  textContent: "This Amasser takes up to 8 of A-Z 0-9 . _ - in a prefix.",
                }),
              ]),
          field("From", from, "narrow"),
          field("To", to, "narrow"),
          field("Leading zeros", zeros, "narrow zeros"),
          field("Separator", sep, "narrow"),
          field("Capacity", capacity, "narrow"),
        ),
        el(
          "label",
          { className: "check", htmlFor: secondId },
          second,
          " ",
          el("span", { textContent: "Each box also has a second number" }),
        ),
        secondFields,
        el(
          "label",
          { className: "check", htmlFor: reservedId },
          reserved,
          " ",
          el("span", { textContent: "Reserved: keep these boxes out of the automatic fill" }),
        ),
        el(
          "div",
          { className: "per-box" },
          el("p", { className: "hint", textContent: "Boxes with their own capacity" }),
          entries,
        ),
        small("Add a box capacity", () => {
          const row = entryRow("", "", entries);
          entries.append(row);
          row.querySelector("input").focus();
          changed();
        }),
        sum,
        errs,
        el(
          "div",
          { className: "row group-actions" },
          small("Move up", () => move(li, -1)),
          small("Move down", () => move(li, 1)),
          small("Remove group", () => {
            const next = li.nextElementSibling || li.previousElementSibling;
            li.remove();
            numberRows();
            changed();
            (next ? next.querySelector("input") : $("amasser-group-add")).focus();
          }),
        ),
      );
      const sync = () => {
        const k = kindOfEnds(from.value, to.value);
        fs1.querySelector(".zeros").hidden = k !== "numbers";
        // An empty end shows the end that it stands for.
        to.placeholder = (k && amasserLayout.defaultTo(from.value.trim().toUpperCase(), k)) || "";
        sto.placeholder = amasserLayout.defaultTo(sfrom.value, "numbers");
        secondFields.hidden = !second.checked;
      };
      from.addEventListener("input", sync);
      to.addEventListener("input", sync);
      sfrom.addEventListener("input", sync);
      second.addEventListener("change", sync);
      // Fill the row from a group of the spec.
      const p = g.primary || { kind: "letters" };
      sep.value = g.sep || "";
      prefix.value = g.prefix || "";
      from.value = p.from === undefined ? "" : p.from;
      to.value = p.to === undefined ? "" : p.to;
      zeros.value = p.leadingZeros || "";
      if (g.secondary) {
        second.checked = true;
        sfrom.value = g.secondary.from;
        sto.value = g.secondary.to === undefined ? "" : g.secondary.to;
        szeros.value = g.secondary.leadingZeros || "";
      }
      li.dataset.suffix = g.suffix || "";
      capacity.value = g.capacity === undefined ? "" : g.capacity;
      reserved.checked = g.reserved === true;
      for (const [id, cap] of Object.entries(g.perBox || {})) {
        entries.append(entryRow(id, cap, entries));
      }
      sync();
      li.append(fs1);
      return li;
    };

    const blockedRow = (r) => {
      const li = el(
        "li",
        { className: "entry" },
        field("Box", text(), "narrow"),
        field("From position", text({ inputMode: "numeric", maxLength: 5 }), "narrow"),
        field("To position", text({ inputMode: "numeric", maxLength: 5 }), "narrow"),
      );
      const inputs = li.querySelectorAll("input");
      ["box", "bfrom", "bto"].forEach((n, i) => {
        inputs[i].dataset.f = n;
      });
      inputs[0].value = r.box || "";
      inputs[1].value = r.from === undefined || Number.isNaN(r.from) ? "" : r.from;
      inputs[2].value = r.to === undefined || Number.isNaN(r.to) ? "" : r.to;
      const msg = el("span", { className: "row-error", role: "status" });
      msg.dataset.part = "error";
      li.append(
        small("Remove", () => {
          const next = li.nextElementSibling || li.previousElementSibling;
          li.remove();
          changed();
          (next ? next.querySelector("input") : $("amasser-blocked-add")).focus();
        }),
        msg,
      );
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
        li.querySelector('[data-f="prefix"]').setAttribute("aria-label", "Prefix of group " + n);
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
      blockedEl.replaceChildren(...(spec.blocked || []).map(blockedRow));
      numberRows();
    };

    // ---- checking and showing ----

    const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

    // The first two and the last two of a list; a gap mark between them.
    const ends = (list) =>
      list.length > 4 ? [...list.slice(0, 2), null, ...list.slice(-2)] : list;

    // grid shows the boxes of a group as a table: a row for each primary value,
    // a cell for each box of the row ("A1 (A100-A199)"). Only the first and the
    // last two rows and columns show; the table scrolls across on a narrow screen.
    const grid = (holder, boxes, n) => {
      const g = amasserLayout.gridOf(boxes).groups[0];
      const gap = () => el("td", { className: "gap", textContent: "…" });
      const body = el("tbody");
      for (const row of ends(g.rows)) {
        const tr = el("tr");
        if (row === null) {
          tr.append(el("th", { scope: "row", className: "gap", textContent: "…" }));
          tr.append(...ends(g.rows[0].cells).map(() => gap()));
        } else {
          tr.append(el("th", { scope: "row", textContent: row.label }));
          tr.append(
            ...ends(row.cells).map((b) =>
              b === null ? gap() : el("td", { textContent: amasserLayout.cellText(b) }),
            ),
          );
        }
        body.append(tr);
      }
      const wrap = el(
        "div",
        { className: "grid-scroll", role: "region", tabIndex: 0 },
        el("table", { className: "box-grid" }, body),
      );
      wrap.setAttribute("aria-label", `Boxes of group ${n}`);
      holder.replaceChildren(wrap);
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
      const ids = new Set();
      const made = new Map();
      let twiceBad = false;
      let prefixBad = false;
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
          prefixBad = true;
        }
        if (spec.groups[i].twice) {
          message = "box " + spec.groups[i].twice + " is listed twice";
          twiceBad = true;
        }
        errs.replaceChildren(...(message ? [el("li", { textContent: message })] : []));
        li.querySelector(".group").toggleAttribute("data-invalid", Boolean(message));
        const sum = li.querySelector('[data-part="summary"]');
        if (one.boxes) {
          for (const b of one.boxes) {
            ids.add(b.id);
            made.set(b.id, b);
            for (const r of spec.blocked || []) {
              if (r.box === b.id && Number.isInteger(r.from) && Number.isInteger(r.to)) {
                b.blocked.push([r.from, r.to]);
              }
            }
          }
          grid(sum, one.boxes, i + 1);
        } else {
          sum.replaceChildren();
        }
      });
      // A blocked range: the message is next to its row.
      let blockedBad = false;
      [...blockedEl.children].forEach((li, i) => {
        const r = spec.raw[i];
        let message = "";
        if (r && (r.box || !Number.isNaN(r.from) || !Number.isNaN(r.to))) {
          const box = made.get(r.box);
          if (r.box === "" || (ids.size > 0 && !ids.has(r.box))) {
            message = r.box === "" ? "name a box" : "box " + r.box + " is not in the layout";
          } else if (
            box &&
            !(
              Number.isInteger(r.from) &&
              Number.isInteger(r.to) &&
              r.from >= 0 &&
              r.to >= r.from &&
              r.to < box.capacity
            )
          ) {
            message = "positions are from 0 to " + (box.capacity - 1) + ", and do not go down";
          } else if (!box && !(Number.isInteger(r.from) && Number.isInteger(r.to))) {
            message = "the positions are numbers";
          }
        }
        blockedBad ||= message !== "";
        li.querySelector('[data-part="error"]').textContent = message;
      });
      general.replaceChildren(
        ...messages(
          rest.filter((e) => !/blocked range/.test(e.message)),
          "Group",
        ),
      );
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
      if (!whole || whole.errors || blockedBad || twiceBad || prefixBad) {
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
    blockedEl.addEventListener("input", changed);
    groupsEl.addEventListener("change", changed);
    for (const el1 of [groupsEl, blockedEl, formEl]) {
      el1.addEventListener("focusout", (e) => {
        if (!formEl.contains(e.relatedTarget)) {
          clearTimeout(timer);
          save();
        }
      });
    }
    $("amasser-group-add").addEventListener("click", () => {
      const li = groupRow({
        primary: { kind: "letters", from: "A", to: "A" },
        capacity: 100,
      });
      groupsEl.append(li);
      numberRows();
      changed();
      li.querySelector("input").focus();
    });
    $("amasser-blocked-add").addEventListener("click", () => {
      const li = blockedRow({});
      blockedEl.append(li);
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
    // The stage of a deck is small text under the status. It shows only when it
    // says more than the status: "Registered" twice would be noise.
    const stages = {
      registered: "Registered",
      done: "Done",
    };
    const stageWord = (it, state) => {
      const w = typeof it.stage === "string" ? stages[it.stage] : undefined;
      return w && w !== state ? w : "";
    };
    // A deck that waits for Decks to load it: the stage importing, or the status waiting
    // (after an edit). Its line has a turning hourglass.
    const importing = (it) => it.stage === "importing" || it.status === "waiting";
    // The name to show: only what the extension knows. A deck in progress has a quiet
    // placeholder, and any other deck without a name shows the location alone.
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
          : items.filter((i) => i.status === "error").length;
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
      } else if (busy(it)) {
        title.append(
          el("span", { className: "dash", textContent: "—", ariaHidden: "true" }),
          el("span", { className: "name pending", textContent: "Looking up the name…" }),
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
      if (it.status === "error") {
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
      if (typeof it.deckId === "string" && UUID.test(it.deckId)) {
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
      submit(text).then(() => code.focus());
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
    });
    let session = null;
    const lastSeen = new Map();
    let starting = false;
    const stopCamera = () => {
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
      // One stream at a time: a second start would orphan the first.
      if (session || starting) {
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
      // The tile shows a spinner from the click until the video plays.
      const tile = $("scan-camera");
      tile.classList.add("busy");
      tile.setAttribute("aria-busy", "true");
      try {
        const s = await globalThis.scanCamera.open({
          video,
          urls: urlsOf(),
          onStatus: (t) => {
            note.textContent = t;
            note.hidden = false;
          },
          // A track that ends (the camera is taken, unplugged) ends the scan.
          onEnded: stopCamera,
        });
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
        stopCamera();
        note.textContent = "The camera did not start: " + String(err.message || err);
        note.hidden = false;
      } finally {
        starting = false;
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
    for (const id of ["scan-archivist-intro", "scan-enable-label", "scan-rescan", "scan-fill"]) {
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
      $(id).textContent = typeof v === "string" && v ? ` (for example ${v})` : "";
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
    // The line says which Master Vault account gets the decks. A scan registers to
    // the account behind the cookie of keyforgegame.com now, not to one of the
    // accounts in the list: only the extension knows it (scanAccount,
    // scanAccountState). An old extension does not say, so the list stands in.
    const view = (st) => {
      const mv = (st.accounts || []).filter((a) => a.site === "mv");
      const denied = Boolean(st.access) && st.access.mv !== true;
      const name = acct.scanAccount && (acct.scanAccount.name || acct.scanAccount.id);
      // The account state of the extension says what the scan will do now, so it
      // goes first; the access of the state list is for an extension without it.
      if (acct.scanAccountState === "no-access") {
        return { text: "MV: allow access", action: "allow" };
      }
      if (acct.scanAccountState === "signed-out") {
        return { text: "MV: sign in", action: "signin" };
      }
      if (acct.scanAccountState === "ok" && name) {
        return { text: `MV: ${String(name)}`, action: "" };
      }
      if (denied) {
        return { text: "MV: allow access", action: "allow" };
      }
      if (!state) {
        return { text: "", action: "" };
      }
      const out = mv.filter((a) => a.signedOut);
      if (mv.length === 0 || out.length > 0) {
        return { text: "MV: sign in", action: "signin" };
      }
      return { text: `MV: ${mv.map((a) => a.username || a.id).join(", ")}`, action: "" };
    };
    const render = (st) => {
      const v = view(st);
      const key = JSON.stringify([v.text, v.action]);
      if (key === boxKey) {
        return;
      }
      boxKey = key;
      text.textContent = v.text;
      const kids = [];
      if (v.action === "signin") {
        kids.push(
          button("Sign in", true, () =>
            window.open("https://www.keyforgegame.com/my-decks", "_blank", "noopener"),
          ),
        );
      }
      // The extension opens its own page for the grant: only a click there can grant it.
      if (v.action === "allow") {
        const allow = button("Allow", false, () =>
          ask({ type: "ALLOW_SITE", site: "mv" }).catch(showError),
        );
        allow.setAttribute("aria-label", "Allow Amasser to use Master Vault");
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
