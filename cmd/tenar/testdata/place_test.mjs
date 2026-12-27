// Prøver kva tid plass.js lagrar staden, og kva tid stonga gjeng undan.
// Køyrd av TestPlaceSaves; aaleine: node testdata/place_test.mjs
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";
const SOURCE = readFileSync(new URL("../statisk/plass.js",
  import.meta.url), "utf8");

// page er ei side med eitt ark, og ei klokka ein stiller sjølv.
function page() {
  let now = 1e6, timers = [], n = 0;
  const on = {}, sent = [], later = [];
  const listen = (type, f) => (on[type] ||= []).push(f);
  const fire = (type) => (on[type] || []).forEach((f) => f({ type }));
  const block = { id: "a2.b7", dataset: {},
    getBoundingClientRect: () => ({ top: 10, bottom: 90 }) };
  const sheet = { querySelectorAll: (q) => q === ".sidetal" ? [] : [block],
    getBoundingClientRect: () => ({ top: -win.scrollY, height: 5000 }) };
  const names = new Set(), bar = { offsetHeight: 70, style: {},
    classList: { add: (c) => names.add(c), remove: (c) => names.delete(c),
      contains: (c) => names.has(c) },
    querySelector: () => null,
    getBoundingClientRect: () => ({ bottom: names.size ? -16 : 70 }) };
  const text = { textContent: "" };
  const line = { firstElementChild: { style: {} },
    dataset: { bok: "eiga", del: "1", before: "0", part: "10", all: "20" } };
  const document = { documentElement: { scrollHeight: 5000,
    style: { setProperty() {} } }, visibilityState: "visible",
  getElementById: (id) => ({ linja: line, prosent: text })[id] || null,
  querySelector: (q) => q.startsWith(".bolk") ? sheet
    : { ".bokstong": bar, ".spine[open]": win.list,
      ".rift:not(.open)": win.moving }[q] || null,
  querySelectorAll: () => [], addEventListener: listen };
  const win = { document, scrollY: 0, innerHeight: 800, moving: null,
    list: null,
    location: { hash: "" }, navigator: { onLine: true },
    URLSearchParams, addEventListener: listen,
    getComputedStyle: () => ({ lineHeight: "30px" }),
    requestAnimationFrame: (f) => f(),
    fetch: (u, o) => { sent.push(new Map(o.body)); return Promise.resolve(); },
    Fraakopla: { hending: (h, ago) => later.push({ ...h, ago }) },
    setTimeout: (f, ms) => { timers.push({ id: ++n, at: now + ms, f });
      return n; },
    clearTimeout: (id) => { timers = timers.filter((t) => t.id !== id); },
    Date: { now: () => now } };
  win.window = win;
  vm.runInNewContext(SOURCE, win);
  const wait = (ms) => {
    now += ms;
    const due = timers.filter((t) => t.at <= now);
    timers = timers.filter((t) => t.at > now);
    due.forEach((t) => t.f());
  };
  return { win, sent, later, wait, fire, text, line,
    away: () => names.has("away"),
    scroll(y) { win.scrollY = y; fire("scroll"); },
    hide() { document.visibilityState = "hidden";
      fire("visibilitychange"); } };
}

{ // ei side som berre er opna, lagrar ingenting
  const p = page();
  p.wait(60000);
  p.fire("pointerdown");
  p.wait(60000);
  p.hide();
  assert.equal(p.sent.length, 0);
}
{ // det eit skript rullar, tel ikkje
  const p = page();
  p.wait(5000);
  p.scroll(300); // nettlesaren set sida attende
  p.fire("click");
  p.fire("pointerdown");
  p.fire("jump");
  p.scroll(600);
  p.wait(5000);
  assert.equal(p.sent.length, 0);
}
{ // lesaren rullar: éin gong, med tidi fraa rullingi
  const p = page();
  p.wait(5000);
  p.fire("wheel");
  p.scroll(100);
  p.wait(300);
  p.scroll(200);
  p.wait(1500);
  assert.equal(p.sent.length, 1);
  assert.equal(p.sent[0].get("blokk"), "a2.b7");
  assert.equal(p.sent[0].get("ago"), "1500");
  p.wait(60000);
  p.hide();
  assert.equal(p.sent.length, 1);
}
{ // utan nett kjem tidi med i utboksen
  const p = page();
  p.win.navigator.onLine = false;
  p.wait(5000);
  p.fire("keydown");
  p.scroll(400);
  p.wait(900);
  assert.equal(p.later.length, 1);
  assert.equal(p.later[0].ago, 900);
}
{ // stonga gjeng undan nedyver og kjem att uppyver
  const p = page();
  p.scroll(400);
  assert.equal(p.away(), false); // nettlesaren sette sida attende
  p.fire("wheel");
  p.scroll(420);
  assert.equal(p.away(), false);
  p.scroll(430);
  assert.equal(p.away(), true);
  p.scroll(422);
  assert.equal(p.away(), true);
  p.scroll(410);
  assert.equal(p.away(), false);
  p.scroll(600);
  p.scroll(30); // øvst paa sida
  assert.equal(p.away(), false);
  p.scroll(600);
  p.fire("jump");
  p.scroll(300); // eit skript flytte sida
  assert.equal(p.away(), true);
}
{ // stonga stend medan innhaldslista er open
  const p = page();
  p.fire("wheel");
  p.win.list = { querySelector: () => null };
  p.scroll(500);
  assert.equal(p.away(), false);
}
{ // prosenten og lina segjer det same
  const p = page();
  p.fire("wheel");
  p.scroll(2100);
  assert.equal(p.text.textContent, "25 %");
  assert.equal(p.line.firstElementChild.style.width, "25.00%");
}
