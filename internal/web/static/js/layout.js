// The box layout of Amasser (keyforge-amasser ADR 0002, with the amendment of
// 2026-12-30). This is a port of src/scan/layout.ts of the extension: keep the
// two in step. The sync page uses it for the group editor, its live preview
// and the box picker. The extension reads the setting again, so the text it
// saves is the truth.
//
// A layout is the JSON of version 2 ({"v": 2, "groups": [...]}) or the old
// text (one line for a box or a range of boxes, a capacity and a flag).
// parseLayout reads both and returns {boxes, spec} or {errors}.
(() => {
  "use strict";

  const maxBoxes = 1000;
  const maxCapacity = 10000;
  const maxGroups = 200;
  const maxEntries = 1000;
  const maxSep = 16;
  const maxPrefix = 16;

  // Control, bidi and zero-width characters, except U+200D (joiner) and U+FE0F
  // (emoji variation selector), which emoji need. U+2028 and U+2029 go too.
  // eslint-disable-next-line no-control-regex
  const invisibleRe =
    /[\u0000-\u001f\u007f-\u009f\u061c\u180e\u200b\u200c\u200e\u200f\u202a-\u202e\u2028\u2029\u2060-\u2069\ufeff]/gu;
  // cleanPrefix strips what a prefix cannot have. It does not trim or change case.
  const cleanPrefix = (t) => t.replace(invisibleRe, "");
  // fold is the simple case folding of the matching: each code point to its
  // lower case, unless that makes more than one code point.
  const fold = (t) =>
    Array.from(t, (c) => {
      const l = c.toLowerCase();
      return Array.from(l).length === 1 ? l : c;
    }).join("");
  const maxNum = 999999;
  const idRe = /^([A-Z]{1,8})(\d{1,6})$/;

  const isInt = (n, min, max) =>
    typeof n === "number" && Number.isInteger(n) && n >= min && n <= max;

  // Letters count like the columns of a spreadsheet: A to Z, then AA to ZZ,
  // then AAA. A range can start and end with different lengths (A to CC).
  const letterNum = (s) => {
    let n = 0;
    for (const c of s) {
      n = n * 26 + (c.charCodeAt(0) - 64);
    }
    return n;
  };

  const letterStr = (n) => {
    let s = "";
    while (n > 0) {
      const r = (n - 1) % 26;
      s = String.fromCharCode(65 + r) + s;
      n = (n - 1 - r) / 26;
    }
    return s;
  };

  const pad = (n, w) => String(n).padStart(w, "0");

  // The padding of a group, as the extension has it: pad true writes exactly the
  // digits of capacity - 1 (capacity 100: 00 to 99, capacity 10: 0 to 9), pad
  // false writes no zeros (A5, A10), and a layout stored before pad (missing)
  // has at least 2 digits.
  const padding = (b) => (b.pad === undefined ? "legacy" : b.pad ? "exact" : "none");
  const width = (b) => {
    const digits = String(b.capacity - 1).length;
    const p = padding(b);
    return p === "exact" ? digits : p === "none" ? 1 : Math.max(2, digits);
  };

  // slotOf is the slot of a position in a box: box B2 and 15 make "B215".
  const slotOf = (b, pos) =>
    `${b.head}${padding(b) === "none" ? String(pos) : String(pos).padStart(width(b), "0")}`;

  const posOf = (b, slot) => {
    if (!slot.startsWith(b.head)) {
      return null;
    }
    const d = slot.slice(b.head.length);
    if (padding(b) === "none") {
      return /^(?:0|[1-9]\d*)$/.test(d) && d.length <= 9 && Number(d) < b.capacity
        ? Number(d)
        : null;
    }
    return d.length === width(b) && /^\d+$/.test(d) && Number(d) < b.capacity ? Number(d) : null;
  };

  const isEmpty = (v) => v === undefined || v === null || v === "";

  // nextTen is the end of a range without one: the next multiple of 10 above
  // the start (4 gives 10, 32 gives 40, 156 gives 160).
  const nextTen = (n) => (Math.floor(n / 10) + 1) * 10;

  // defaultTo is the end that an empty "to" stands for, or "" when the start
  // does not say: Z for letters (ZZ for a start of two letters), the next
  // multiple of 10 for numbers.
  const defaultTo = (from, kind) => {
    const t = String(from === undefined || from === null ? "" : from).trim();
    if (kind === "letters") {
      return /^[A-Z]{1,8}$/.test(t) ? "Z".repeat(t.length) : "";
    }
    return /^\d+$/.test(t) ? String(nextTen(Number(t))) : "";
  };

  // withKind fills in the kind of the primary index when it is missing and
  // obvious, from the JS types only (as layout.ts does): two strings are
  // letters, two numbers are numbers. Anything else is left for checkGroup.
  const withKind = (g) => {
    const p = g === null || typeof g !== "object" ? null : g.primary;
    if (p === null || p === undefined || typeof p !== "object" || p.kind !== undefined) {
      return g;
    }
    const kind =
      typeof p.from === "string" && (typeof p.to === "string" || isEmpty(p.to))
        ? "letters"
        : typeof p.from === "number" && (typeof p.to === "number" || isEmpty(p.to))
          ? "numbers"
          : undefined;
    return kind === undefined ? g : { ...g, primary: { ...p, kind } };
  };

  // normalize cleans the prefix and fills in an end that was left empty:
  // letters to Z (as many as the start has), numbers to the next multiple of
  // 10 above the start; the secondary index the same.
  const normalize = (g) => {
    if (g === null || typeof g !== "object") {
      return g;
    }
    let out = g;
    if (typeof g.prefix === "string") {
      const prefix = cleanPrefix(g.prefix);
      out = prefix === g.prefix ? out : { ...out, prefix };
    }
    if (typeof g.sep === "string") {
      const sep = cleanPrefix(g.sep);
      out = sep === g.sep ? out : { ...out, sep };
    }
    const p = g.primary;
    if (p !== null && typeof p === "object" && isEmpty(p.to)) {
      if (p.kind === "letters" && typeof p.from === "string" && /^[A-Z]{1,8}$/.test(p.from)) {
        out = { ...out, primary: { ...out.primary, to: "Z".repeat(p.from.length) } };
      } else if (p.kind === "numbers" && Number.isInteger(p.from)) {
        out = { ...out, primary: { ...out.primary, to: nextTen(p.from) } };
      }
    }
    const sec = g.secondary;
    if (sec !== null && typeof sec === "object" && isEmpty(sec.to)) {
      if (sec.kind === "letters" && typeof sec.from === "string" && /^[A-Z]{1,8}$/.test(sec.from)) {
        out = { ...out, secondary: { ...sec, to: "Z".repeat(sec.from.length) } };
      } else if (sec.kind !== "letters" && Number.isInteger(sec.from)) {
        out = { ...out, secondary: { ...sec, to: nextTen(sec.from) } };
      }
    }
    return out;
  };

  // withSecondaryKind: a secondary with a string start and no kind is a letter index.
  const withSecondaryKind = (g) => {
    const sec = g === null || typeof g !== "object" ? null : g.secondary;
    if (sec === null || sec === undefined || typeof sec !== "object" || sec.kind !== undefined) {
      return g;
    }
    return typeof sec.from === "string" && (typeof sec.to === "string" || isEmpty(sec.to))
      ? { ...g, secondary: { ...sec, kind: "letters" } }
      : g;
  };

  const secondaryCount = (x) =>
    x.kind === "letters" ? letterNum(x.to) - letterNum(x.from) + 1 : x.to - x.from + 1;

  const primaryCount = (p) =>
    p.kind === "letters" ? letterNum(p.to) - letterNum(p.from) + 1 : p.to - p.from + 1;

  const checkGroup = (o) => {
    if (o === null || typeof o !== "object") {
      return "the group is not an object";
    }
    // The prefix is any text, as typed.
    if (
      o.prefix !== undefined &&
      (typeof o.prefix !== "string" || [...o.prefix].length > maxPrefix)
    ) {
      return `the prefix is up to ${maxPrefix} characters`;
    }
    if (o.suffix !== undefined) {
      return "suffix is no longer supported: remove it from the group";
    }
    if (o.sep !== undefined) {
      if (typeof o.sep !== "string" || [...o.sep].length > maxSep) {
        return `the separator is up to ${maxSep} characters`;
      }
      if (o.sep !== "" && o.secondary === undefined) {
        return "a separator needs a secondary index";
      }
    }
    if (o.pad !== undefined && typeof o.pad !== "boolean") {
      return "pad is true or false";
    }
    const p = o.primary;
    if (p === undefined || p === null || typeof p !== "object") {
      return "the group needs a primary index";
    }
    if (p.kind === "letters") {
      const ok = (s) => typeof s === "string" && /^[A-Z]{1,8}$/.test(s);
      if (!ok(p.from) || !ok(p.to)) {
        return "a letter index is 1 to 8 capital letters";
      }
      if (letterNum(p.to) < letterNum(p.from)) {
        return `the letter range ${p.from}-${p.to} goes down`;
      }
    } else if (p.kind === "numbers") {
      if (!isInt(p.from, 0, maxNum) || !isInt(p.to, 0, maxNum) || p.to < p.from) {
        return `a number index is a range from 0 to ${maxNum} that does not go down`;
      }
      if (p.leadingZeros !== undefined && !isInt(p.leadingZeros, 0, 6)) {
        return "leadingZeros is a width from 0 to 6";
      }
    } else {
      return 'the primary index is "letters" or "numbers" (or from and to, both letters or both numbers)';
    }
    const s = o.secondary;
    if (s !== undefined) {
      if (s === null || typeof s !== "object") {
        return "the secondary index is a number range or a letter range";
      }
      if (s.kind === "letters") {
        const ok = (x) => typeof x === "string" && /^[A-Z]{1,8}$/.test(x);
        if (!ok(s.from) || !ok(s.to)) {
          return "a letter index is 1 to 8 capital letters at both ends (A to CC is A..Z, AA..CC)";
        }
        if (letterNum(s.to) < letterNum(s.from)) {
          return `the letter range ${s.from}-${s.to} goes down`;
        }
      } else if (s.kind !== undefined && s.kind !== "numbers") {
        return 'the secondary index is "numbers" or "letters"';
      } else {
        if (!isInt(s.from, 0, maxNum) || !isInt(s.to, 0, maxNum) || s.to < s.from) {
          return `the secondary index is a range from 0 to ${maxNum} that does not go down`;
        }
        if (s.leadingZeros !== undefined && !isInt(s.leadingZeros, 0, 6)) {
          return "leadingZeros is a width from 0 to 6";
        }
      }
    }
    if (!isInt(o.capacity, 1, maxCapacity)) {
      return `the capacity is a number from 1 to ${maxCapacity}`;
    }
    return null;
  };

  const expand = (g, index) => {
    const out = [];
    const prefix = g.prefix || "";
    const p = g.primary;
    const n = primaryCount(p);
    for (let i = 0; i < n; i++) {
      const primaryNum = p.kind === "numbers" ? p.from + i : null;
      const primaryPad = p.kind === "numbers" ? p.leadingZeros || 0 : 0;
      const primary =
        p.kind === "letters" ? letterStr(letterNum(p.from) + i) : pad(primaryNum, primaryPad);
      const sx = g.secondary;
      const letters = sx !== undefined && sx.kind === "letters";
      const from = sx === undefined ? 0 : letters ? letterNum(sx.from) : sx.from;
      const to = sx === undefined ? 0 : letters ? letterNum(sx.to) : sx.to;
      const sep = sx === undefined ? "" : g.sep || "";
      for (let sec = from; sec <= to; sec++) {
        const secondary = sx === undefined ? null : sec;
        const secondaryPad = sx === undefined || letters ? 0 : sx.leadingZeros || 0;
        const secondaryText =
          secondary === null ? "" : letters ? letterStr(secondary) : pad(secondary, secondaryPad);
        const head = `${prefix}${primary}${secondary === null ? "" : `${sep}${secondaryText}`}`;
        out.push({
          id: head,
          primary,
          secondary,
          head,
          capacity: g.capacity,
          baseCapacity: g.capacity,
          reserved: g.reserved === true,
          pad: g.pad,
          group: index,
          blocked: [],
        });
      }
    }
    return out;
  };

  // span is where two index ranges of one kind meet, and how to write a place.
  const span = (a, b) => {
    const la = a.kind === "letters";
    if (la !== (b.kind === "letters")) {
      return null;
    }
    let lo;
    let hi;
    let name;
    if (la) {
      lo = Math.max(letterNum(a.from), letterNum(b.from));
      hi = Math.min(letterNum(a.to), letterNum(b.to));
      name = letterStr;
    } else {
      if ((a.leadingZeros || 0) !== (b.leadingZeros || 0)) {
        return null;
      }
      const w = a.leadingZeros || 0;
      lo = Math.max(a.from, b.from);
      hi = Math.min(a.to, b.to);
      name = (n) => pad(n, w);
    }
    return hi < lo ? null : { lo, hi, name };
  };

  // overlap tells if two groups make the same boxes (same prefix, separator,
  // and ranges that meet). It returns where, such as "A1-A5".
  const overlap = (a, b) => {
    const same =
      fold(a.prefix || "") === fold(b.prefix || "") &&
      (a.secondary === undefined) === (b.secondary === undefined) &&
      (a.secondary === undefined || fold(a.sep || "") === fold(b.sep || ""));
    if (!same) {
      return null;
    }
    const p = span(a.primary, b.primary);
    if (p === null) {
      return null;
    }
    const prefix = a.prefix || "";
    const join = (x, y) => (x === y ? x : `${x}-${y}`);
    if (a.secondary === undefined) {
      return join(`${prefix}${p.name(p.lo)}`, `${prefix}${p.name(p.hi)}`);
    }
    const q = span(a.secondary, b.secondary);
    if (q === null) {
      return null;
    }
    const sep = a.sep || "";
    return join(
      `${prefix}${p.name(p.lo)}${sep}${q.name(q.lo)}`,
      `${prefix}${p.name(p.hi)}${sep}${q.name(q.hi)}`,
    );
  };

  // The most positions that the collision checks of one layout walk.
  const workBudget = 2000000;

  // collides tells if two boxes can have the same slot name: B1 with
  // capacity 1000 and B10 with capacity 100 both have "B1050". It returns
  // null when the work is spent.
  const collides = (a0, b0, work) => {
    // Slot names match without case, so the heads are compared folded.
    const a = { ...a0, head: fold(a0.head) };
    const b = { ...b0, head: fold(b0.head) };
    // Fixed widths that differ never meet; an unpadded box has every width.
    if (
      padding(a) !== "none" &&
      padding(b) !== "none" &&
      width(a) + a.head.length !== width(b) + b.head.length
    ) {
      return false;
    }
    if (!a.head.startsWith(b.head) && !b.head.startsWith(a.head)) {
      return false;
    }
    work.left -= a.capacity;
    if (work.left < 0) {
      return null;
    }
    for (let pos = 0; pos < a.capacity; pos++) {
      if (posOf(b, fold(slotOf(a, pos))) !== null) {
        return true;
      }
    }
    return false;
  };

  // compile checks a layout spec and makes its boxes. An error names the
  // group (the line is the group number, from 1; 0 is the whole layout).
  const compile = (spec) => {
    const errors = [];
    const err = (line, message) => {
      if (!errors.some((e) => e.line === line)) {
        errors.push({ line, message });
      }
    };
    if (spec.groups.length === 0) {
      return { errors: [{ line: 0, message: "the layout has no boxes" }] };
    }
    if (spec.groups.length > maxGroups) {
      return { errors: [{ line: 0, message: `the layout has more than ${maxGroups} groups` }] };
    }
    const boxes = [];
    const seen = [];
    const folded = new Set();
    const byId = new Map();
    spec.groups.forEach((raw, gi) => {
      const line = gi + 1;
      const g = normalize(withSecondaryKind(withKind(raw)));
      const bad = checkGroup(g);
      if (bad !== null) {
        err(line, bad);
        return;
      }
      const sec = g.secondary === undefined ? 1 : secondaryCount(g.secondary);
      if (boxes.length + primaryCount(g.primary) * sec > maxBoxes) {
        err(line, `the layout has more than ${maxBoxes} boxes`);
        return;
      }
      let hit = null;
      for (const [other, oi] of seen) {
        const at = overlap(other, g);
        if (at !== null) {
          hit = `Group ${oi + 1} and group ${line} overlap at ${at}`;
          break;
        }
      }
      if (hit !== null) {
        err(line, hit);
        return;
      }
      seen.push([g, gi]);
      const made = expand(g, gi);
      const dup = made.find((b) => byId.has(b.id) || folded.has(fold(b.id)));
      if (dup !== undefined) {
        err(line, `box ${dup.id} is already in the layout`);
        return;
      }
      const entries = Object.entries(g.perBox || {});
      if (entries.length > maxEntries) {
        err(line, `more than ${maxEntries} boxes with their own capacity`);
        return;
      }
      for (const [id, cap] of entries) {
        const b = made.find((x) => x.id === id);
        if (b === undefined) {
          err(line, `perBox names box ${id}, which is not in this group`);
        } else if (!isInt(cap, 1, maxCapacity)) {
          err(line, `the capacity of box ${id} is a number from 1 to ${maxCapacity}`);
        } else {
          b.capacity = cap;
        }
      }
      for (const b of made) {
        folded.add(fold(b.id));
        byId.set(b.id, b);
        boxes.push(b);
      }
    });
    const blocked = spec.blocked || [];
    if (blocked.length > maxEntries) {
      err(0, `more than ${maxEntries} blocked ranges`);
    }
    for (const r of blocked.slice(0, maxEntries)) {
      const b = r && typeof r.box === "string" ? byId.get(r.box) : undefined;
      if (b === undefined) {
        err(0, `a blocked range names box ${String(r && r.box)}, which is not in the layout`);
      } else if (
        !isInt(r.from, 0, b.capacity - 1) ||
        !isInt(r.to, 0, b.capacity - 1) ||
        r.to < r.from
      ) {
        err(0, `the blocked range of box ${b.id} is positions from 0 to ${b.capacity - 1}`);
      } else {
        b.blocked.push([r.from, r.to]);
      }
    }
    if (errors.length === 0) {
      const work = { left: workBudget };
      for (let j = 1; j < boxes.length && errors.length === 0; j++) {
        const b = boxes[j];
        for (const x of boxes.slice(0, j)) {
          const hit = collides(x, b, work);
          if (hit === null) {
            err(0, "the layout is too complex to check: use fewer boxes with the same names");
            break;
          }
          if (hit) {
            err(
              b.group + 1,
              `box ${b.id} and box ${x.id} would have the same slot names: turn on padding or change the capacity`,
            );
            break;
          }
        }
      }
    }
    if (errors.length > 0) {
      return { errors: errors.sort((x, y) => x.line - y.line) };
    }
    return { boxes, spec };
  };

  // readText reads the old text into groups, with the errors of its lines.
  const readText = (text) => {
    const groups = [];
    const lines = [];
    const errors = [];
    const seen = new Set();
    let count = 0;
    const rows = String(text).split(/\r?\n/);
    for (let i = 0; i < rows.length; i++) {
      const line = i + 1;
      const body = rows[i].split("#")[0].trim();
      if (body === "") {
        continue;
      }
      const err = (message) => errors.push({ line, message });
      const [range, cap, ...flags] = body.split(/\s+/);
      const ends = range.toUpperCase().split("-");
      if (ends.length > 2) {
        err(`"${range}" is not a box or a range of boxes`);
        continue;
      }
      const a = idRe.exec(ends[0]);
      const b = ends.length === 2 ? idRe.exec(ends[1]) : a;
      if (a === null || b === null) {
        err(`"${range}" is not a box ID: use letters and a number, for example B2 or D1-D6`);
        continue;
      }
      const letters = a[1];
      const from = Number(a[2]);
      const to = Number(b[2]);
      if (b[1] !== letters) {
        err(`a range needs the same letters on both ends, not "${range}"`);
        continue;
      }
      if (to < from) {
        err(`the range "${range}" goes down`);
        continue;
      }
      if (cap === undefined || !/^\d+$/.test(cap) || Number(cap) < 1 || Number(cap) > maxCapacity) {
        err(`the capacity is missing or is not a number from 1 to ${maxCapacity}`);
        continue;
      }
      const bad = flags.find((f) => f.toLowerCase() !== "reserved");
      if (bad !== undefined) {
        err(`unknown flag "${bad}": the only flag is reserved`);
        continue;
      }
      if (count + (to - from + 1) > maxBoxes) {
        err(`the layout has more than ${maxBoxes} boxes`);
        continue;
      }
      let dup = false;
      for (let n = from; n <= to; n++) {
        if (seen.has(`${letters}${n}`)) {
          err(`box ${letters}${n} is already in the layout`);
          dup = true;
          break;
        }
      }
      if (dup) {
        continue;
      }
      for (let n = from; n <= to; n++) {
        seen.add(`${letters}${n}`);
      }
      count += to - from + 1;
      const g = {
        primary: { kind: "letters", from: letters, to: letters },
        secondary: { from, to },
        capacity: Number(cap),
      };
      if (flags.length > 0) {
        g.reserved = true;
      }
      groups.push(g);
      lines.push(line);
    }
    return { spec: { v: 2, groups }, lines, errors };
  };

  // textToLayout converts the old text to the layout: {boxes, spec} or {errors}.
  const textToLayout = (text) => {
    const r = readText(text);
    const errors = [...r.errors];
    if (r.spec.groups.length === 0) {
      return errors.length > 0
        ? { errors }
        : { errors: [{ line: 0, message: "the layout has no boxes" }] };
    }
    const made = compile(r.spec);
    if (made.errors !== undefined) {
      for (const e of made.errors) {
        const line = e.line === 0 ? 0 : r.lines[e.line - 1];
        if (!errors.some((x) => x.line === line)) {
          errors.push({ line, message: e.message });
        }
      }
    }
    if (errors.length > 0) {
      return { errors: errors.sort((x, y) => x.line - y.line) };
    }
    return made;
  };

  const isJSON = (text) => String(text).trimStart().startsWith("{");

  // parseLayout reads a layout setting: the JSON of version 2 or the old text.
  const parseLayout = (text) => {
    if (!isJSON(text)) {
      return textToLayout(text);
    }
    let v;
    try {
      v = JSON.parse(text);
    } catch {
      return { errors: [{ line: 0, message: "the layout is not valid JSON" }] };
    }
    if (v === null || typeof v !== "object" || v.v !== 2 || !Array.isArray(v.groups)) {
      return { errors: [{ line: 0, message: 'the layout is not {"v": 2, "groups": [...]}' }] };
    }
    if (v.blocked !== undefined && !Array.isArray(v.blocked)) {
      return { errors: [{ line: 0, message: "blocked is a list" }] };
    }
    return compile(v);
  };

  // describe is the preview line of a box: "B2 · B200 to B299 · 100 slots".
  const describe = (b) =>
    `${b.id} · ${slotOf(b, 0)} to ${slotOf(b, b.capacity - 1)} · ` +
    `${b.capacity} slot${b.capacity === 1 ? "" : "s"}${b.reserved ? " · reserved" : ""}`;

  // The first and the last slot that Amasser gives in a box (blocked positions left out).
  const firstLast = (b) => {
    const free = (p) => !b.blocked.some(([f, t]) => p >= f && p <= t);
    let lo = 0;
    while (lo < b.capacity && !free(lo)) {
      lo++;
    }
    let hi = b.capacity - 1;
    while (hi >= 0 && !free(hi)) {
      hi--;
    }
    return lo > hi ? null : [slotOf(b, lo), slotOf(b, hi)];
  };

  // summary is the preview of the boxes of one group: how many boxes, and
  // the first and the last slot of its first and its last box.
  const summary = (boxes) => {
    if (boxes.length === 0) {
      return "";
    }
    const one = (b) => {
      const s = firstLast(b);
      return `${b.id} ${s === null ? "has no free slot" : `${s[0]} to ${s[1]}`}`;
    };
    const n = `${boxes.length} box${boxes.length === 1 ? "" : "es"}`;
    const first = boxes[0];
    const last = boxes[boxes.length - 1];
    return boxes.length === 1 ? `${n} · ${one(first)}` : `${n} · ${one(first)} · ${one(last)}`;
  };

  // blockedCount is the number of blocked positions of a box.
  const blockedCount = (b) => {
    const ranges = [...b.blocked].sort((x, y) => x[0] - y[0]);
    let n = 0;
    let end = -1;
    for (const [from, to] of ranges) {
      const lo = Math.max(from, end + 1);
      if (to >= lo) {
        n += to - lo + 1;
        end = to;
      }
    }
    return n;
  };

  // boxSummary is what the settings page shows of a layout (as in the extension):
  // the number of boxes and slots, and for each group its first two boxes, its
  // last two boxes (not in the first) and its capacity. It is null for a layout
  // with errors.
  const boxSummary = (layout) => {
    if (layout.errors !== undefined) {
      return null;
    }
    const groups = layout.spec.groups.map((g) => ({ first: [], last: [], perBox: g.capacity }));
    let slots = 0;
    for (const b of layout.boxes) {
      slots += b.capacity - blockedCount(b);
    }
    groups.forEach((g, i) => {
      const ids = layout.boxes.filter((b) => b.group === i).map((b) => b.id);
      g.first = ids.slice(0, 2);
      g.last = ids.slice(2).slice(-2);
    });
    return { boxes: layout.boxes.length, slots, groups };
  };

  // rangeText is the first and the last free slot of a box: "A000 - A099".
  const rangeText = (b) => {
    const s = firstLast(b);
    return s === null ? `${b.id} (full)` : `${s[0]} - ${s[1]}`;
  };

  globalThis.amasserLayout = {
    boxSummary,
    cleanPrefix,
    fold,
    rangeText,
    defaultTo,
    parseLayout,
    compile,
    textToLayout,
    slotOf,
    describe,
    summary,
    isJSON,
    maxGroups,
    maxEntries,
  };
})();
