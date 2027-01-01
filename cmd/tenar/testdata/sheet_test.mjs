// Prøver at arket gjeng attende til midten naar rifta er att, og at det
// ligg stilt naar eit nytt ord vert trykt. Køyrd av TestSheetGoesBack;
// aaleine: node testdata/sheet_test.mjs
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";
const SOURCE = readFileSync(new URL("../statisk/bibliotek.js",
  import.meta.url), "utf8");

const WINDOW = 1440, SHEET = 927, MIDDLE = (WINDOW - SHEET) / 2, LEFT = 24;

// page er ei bok med eitt ord, og ei rift som ikkje teiknar noko.
function page() {
  const on = {}, names = new Set();
  const classList = { add: (c) => names.add(c),
    remove: (c) => names.delete(c), contains: (c) => names.has(c) };
  const left = () => names.has("med-fliser") ? LEFT : MIDDLE;
  const volume = { getBoundingClientRect: () => ({ left: left(),
    right: left() + SHEET, top: 0, bottom: 900 }) };
  const element = () => ({ style: {}, dataset: {}, setAttribute() {},
    addEventListener() {}, appendChild: (c) => c, remove() {},
    closest: (q) => q === ".rift" ? { closest: () => ({}) } : null });
  const text = { nodeType: 3, data: "Gudrun", length: 6 };
  const word = { dataset: { b: "a1.b1" }, isConnected: true,
    textContent: "Gudrun", matches: () => false, querySelectorAll: () => [],
    closest: (q) => q === ".stykkeark .tekst" ? word : null };
  const top = { getBoundingClientRect: () => ({ bottom: 60 }) };
  const document = {
    documentElement: { classList, clientWidth: WINDOW, addEventListener() {} },
    body: { appendChild() {} }, addEventListener: (k, f) => { on[k] = f; },
    querySelector: (q) => ({ ".stykkeark": { dataset: { bok: "eiga" } },
      ".volume": volume, ".hylletopp": top })[q] || null,
    querySelectorAll: (q) => q === ".volume" ? [volume] : [],
    elementFromPoint: () => null, createElement: element,
    caretPositionFromPoint: () => ({ offsetNode: text, offset: 2 }),
    createRange: () => ({ setStart() {}, setEnd() {}, selectNodeContents() {},
      startContainer: text, startOffset: 0, toString: () => "",
      getBoundingClientRect: () => ({ left: 0, right: 60, top: 0,
        bottom: 20 }) }) };
  let open = null, card = null;
  const Rift = {
    // Som rift.js: ei ny rift let att den gamle fyrst.
    opne(anchor, fill, val) {
      Rift.lukk();
      open = val;
      const inside = element();
      fill(inside);
      return { innhald: inside, range: anchor.range };
    },
    lukk() { const was = open; open = null; if (was) was.vedLukk(); },
    eigar: () => open ? open.eigar : "", rull: () => 0 };
  const win = { document, Rift, scrollX: 0, scrollY: 0, innerHeight: 900,
    RiftCard: { esc: String, start: () => "", close() {},
      open: (inside, host) => { card = host; } },
    getSelection: () => null, addEventListener() {}, setTimeout, clearTimeout,
    queueMicrotask, matchMedia: () => ({ matches: true }) };
  win.window = win;
  vm.runInNewContext(SOURCE, win);
  return { left, Rift,
    press: () => on.click({ target: word, clientX: 5, clientY: 5 }),
    answer: () => card.desk(1, 1, () => {}) }; // éi flis attmed arket
}

const settled = () => new Promise((r) => setTimeout(r));

async function opened() {
  const p = page();
  p.press();
  await settled();
  p.answer();
  assert.equal(p.left(), LEFT);
  return p;
}

{ // rifta er att: arket ligg der det laag
  const p = await opened();
  p.Rift.lukk();
  await settled();
  assert.equal(p.left(), MIDDLE);
}
{ // eit nytt ord: arket ligg stilt medan svaret er paa veg
  const p = await opened();
  p.press();
  await settled();
  assert.equal(p.left(), LEFT);
  p.answer();
  assert.equal(p.left(), LEFT);
}
{ // ei note i staden for ordet hev ingi flisar
  const p = await opened();
  p.Rift.opne({}, () => {}, { eigar: "note", vedLukk() {} });
  await settled();
  assert.equal(p.left(), MIDDLE);
}
