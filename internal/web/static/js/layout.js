// The box layout of Amasser (keyforge-amasser ADR 0002). This is a port of
// src/scan/layout.ts of the extension: keep the two in step. The scan page
// and the sync page use it for the live preview and the box picker. The
// extension parses the same text again, so the text it saves is the truth.
(() => {
  "use strict";

  const maxBoxes = 1000;
  const maxCapacity = 10000;
  const idRe = /^([A-Z]{1,8})(\d{1,6})$/;

  const width = (b) => Math.max(2, String(b.capacity - 1).length);

  // slotOf is the slot of a position in a box: box B2 and 15 make "B215".
  const slotOf = (b, pos) => `${b.id}${String(pos).padStart(width(b), "0")}`;

  // collides tells if a box a and a box b can have the same slot name:
  // B1 with capacity 1000 and B10 with capacity 100 both have "B1050".
  const collides = (a, b) => {
    if (a.letters !== b.letters || b.id.length <= a.id.length || !b.id.startsWith(a.id)) {
      return false;
    }
    const s = b.id.slice(a.id.length);
    return width(a) === s.length + width(b) && Number(s) * 10 ** width(b) < a.capacity;
  };

  // parseLayout returns {boxes} or {errors: [{line, message}]}.
  const parseLayout = (text) => {
    const boxes = [];
    const errors = [];
    const seen = new Set();
    const boxLine = [];
    const lines = String(text).split(/\r?\n/);
    for (let i = 0; i < lines.length; i++) {
      const line = i + 1;
      const body = lines[i].split("#")[0].trim();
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
      if (boxes.length + (to - from + 1) > maxBoxes) {
        err(`the layout has more than ${maxBoxes} boxes`);
        continue;
      }
      const capacity = Number(cap);
      const reserved = flags.length > 0;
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
        const id = `${letters}${n}`;
        seen.add(id);
        boxes.push({ id, letters, num: n, capacity, reserved });
        boxLine.push(line);
      }
    }
    for (let j = 1; j < boxes.length; j++) {
      const b = boxes[j];
      const a = boxes.slice(0, j).find((x) => collides(x, b) || collides(b, x));
      if (a !== undefined && !errors.some((e) => e.line === boxLine[j])) {
        errors.push({
          line: boxLine[j],
          message: `box ${b.id} and box ${a.id} would have the same slot names`,
        });
      }
    }
    if (errors.length > 0) {
      return { errors: errors.sort((x, y) => x.line - y.line) };
    }
    if (boxes.length === 0) {
      return { errors: [{ line: 0, message: "the layout has no boxes" }] };
    }
    return { boxes };
  };

  // describe is the preview line of a box: "B2 · B200 to B299 · 100 slots".
  const describe = (b) =>
    `${b.id} · ${slotOf(b, 0)} to ${slotOf(b, b.capacity - 1)} · ` +
    `${b.capacity} slot${b.capacity === 1 ? "" : "s"}${b.reserved ? " · reserved" : ""}`;

  globalThis.amasserLayout = { parseLayout, slotOf, describe };
})();
