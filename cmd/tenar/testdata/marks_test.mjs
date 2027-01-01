// Prøver marks.js mot ein tenar som gjer det drill.State.Apply gjer.
// Køyrd av TestMarkBook; aaleine: node testdata/marks_test.mjs
import assert from "node:assert/strict";
import { createRequire } from "node:module";
const markBook = createRequire(import.meta.url)("../statisk/marks.js");

const HEST = "word:bok:hest";
let next = 0;
const mark = (text = "Hest") => ({ id: "m-" + ++next, n: 1, part: 0,
  block: "a1.b1", from: 0, last: "a1.b1", to: text.length, text, note: "",
  card: false });

// reader er ei side og ein tenar. Tenaren hev korti fraa fyrr.
function reader(old = {}) {
  const cards = new Map(Object.entries(old));
  const book = markBook("bok", (m) => ({ type: "card.add",
    card: book.cardId(m), book: "bok", mark: m.id }));
  const send = (events) => events.forEach((e) => {
    if (e.type === "card.remove") cards.delete(e.card);
    if (e.type === "card.add" && !cards.has(e.card)) {
      cards.set(e.card, e.mark || "");
    }
  });
  // answer er svaret paa GET /marks, slik tenaren hev det no.
  const answer = () => ({ cards: Object.fromEntries(cards),
    marks: book.all().map((m) =>
      ({ ...m, card: cards.has(book.cardId(m)) })) });
  return { book, cards, load: () => book.load(answer(), []),
    draw: (on, m, n = 1) => send(book.draw(on, m, n)),
    k: (on, m) => send(book.card(on, m)),
    z: () => send(book.back() || []),
    // Ordboki legg kortet i loggen sjølv, og segjer so fraa.
    dictionary: (card, m) => {
      if (card) send([{ type: "card.add", card }]);
      send(book.carded(card, m));
    } };
}

const kinds = (events) => events.map((e) => [e.type, e.n, e.kind, e.done]);

const tests = {
  "Streken segjer kva slag merket er, og Z set det gamle attende"() {
    const { book } = reader(), m = mark();
    assert.deepEqual(kinds(book.draw(null, m, 4)),
      [["mark.set", 4, "unclear", undefined]]);
    assert.deepEqual(kinds(book.draw(book.find(m.id), null, 1)),
      [["mark.set", 1, "quote", undefined]]);
    assert.deepEqual(kinds(book.back()),
      [["mark.set", 4, "unclear", undefined]]);
    assert.equal(book.find(m.id).kind, "unclear");
  },
  "Eit merke fraa fyrr fær slag berre naar lesaren gjev det eitt"() {
    const { book } = reader(), m = mark();
    book.load({ marks: [m] }, []);
    assert.deepEqual(kinds(book.change([[m, { ...m, note: "ei note" }]])),
      [["note.set", undefined, undefined, undefined]]);
    const old = book.find(m.id);
    assert.ok(!old.kind);
    assert.deepEqual(kinds(book.draw(old, null, 3)),
      [["mark.set", 3, "vocabulary", undefined]]);
    assert.deepEqual(kinds(book.back()),
      [["mark.set", 1, "none", undefined]]);
    assert.equal(book.find(m.id).kind, "");
    assert.equal(book.find(m.id).note, "ei note");
  },
  "Ei hending utan slag held paa slaget, um streken er den same"() {
    const { book } = reader();
    const m = { ...mark(), n: 4, kind: "unclear", done: true }, old = mark();
    const set = (id, more) => ({ type: "mark.set", mark: id, book: "bok",
      part: "a1", block: "a1.b1", from: 0, to: 4, text: "Hest", ...more });
    const is = (id, ...want) => {
      const now = book.find(id);
      assert.deepEqual([now.n, now.kind, now.done], want);
    };
    book.load({ marks: [m, old] }, [set(m.id, { n: 4 }),
      set(old.id, { n: 3 })]);
    is(m.id, 4, "unclear", true);
    is(old.id, 3, "", false);
    book.replay(set(m.id, { n: 2 })); // ny strek er nytt slag
    is(m.id, 2, "typo", false);
    book.replay(set(m.id, { n: 3, done: true }));
    is(m.id, 3, "vocabulary", true);
    book.replay(set(m.id, { n: 3, done: false }));
    is(m.id, 3, "vocabulary", false);
  },
  "Eit merke som er teke or lista, kjem i lista att med ny strek"() {
    const { book } = reader();
    const m = { ...mark(), n: 4, kind: "unclear", done: true };
    book.load({ marks: [m] }, []);
    assert.deepEqual(kinds(book.draw(book.find(m.id), null, 2)),
      [["mark.set", 2, "typo", false]]);
    assert.deepEqual(kinds(book.back()),
      [["mark.set", 4, "unclear", true]]);
    book.change([[book.find(m.id), null]]);
    assert.deepEqual(kinds(book.back()),
      [["mark.set", 4, "unclear", true]]);
  },
  "Eit bokmerke vert sett, teke burt og sett att med Z"() {
    const { book } = reader();
    const b = { part: 1, block: "a2.b3", from: 12, text: "Ho rekna" };
    assert.deepEqual(book.bookmark([], [b]), [{ type: "bookmark.set",
      book: "bok", part: "a2", block: "a2.b3", from: 12, text: "Ho rekna" }]);
    const [there] = book.bookmarks();
    assert.equal(there.id, "bookmark:bok:a2.b3:12");
    assert.deepEqual(book.bookmark([there], []), [{ type: "bookmark.delete",
      book: "bok", part: "a2", block: "a2.b3", from: 12 }]);
    assert.equal(book.bookmarks().length, 0);
    book.back();
    assert.equal(book.bookmarks()[0].text, "Ho rekna");
    book.back();
    assert.equal(book.bookmarks().length, 0);
  },
  "Eit bokmerke som ikkje er sendt, stend etter at tenaren hev svara"() {
    const { book } = reader();
    book.load({ marks: [], bookmarks: [] }, [{ type: "bookmark.set",
      book: "bok", part: "a1", block: "a1.b1", from: 0, text: "Hest" }]);
    assert.equal(book.bookmarks().length, 1);
    assert.equal(book.all().length, 0);
  },
  "Lag kort i ordboki strekar ordet, og Z let kortet standa"() {
    const r = reader(), m = mark();
    r.dictionary(HEST, m);
    assert.equal(r.book.find(m.id).card, true);
    r.z();
    assert.equal(r.book.all().length, 0);
    assert.ok(r.cards.has(HEST));
  },
  "Lag kort paa eit merkt ord gjev ikkje tvo merke"() {
    const r = reader(), m = mark();
    r.draw(null, m, 3);
    r.dictionary(HEST, mark());
    assert.equal(r.book.all().length, 1);
    assert.equal(r.book.find(m.id).n, 3);
    assert.equal(r.book.find(m.id).card, true);
  },
  "Kort av replikken strekar replikken"() {
    const r = reader(), m = mark("Gakk utanum, sa Bøygen.");
    r.dictionary("", m);
    assert.equal(r.book.all().length, 1);
    assert.equal(r.cards.size, 0);
  },
  "K paa eit nytt merke held kortet som fanst"() {
    for (const loaded of [true, false]) {
      const r = reader({ [HEST]: "m-old" }), m = mark();
      if (loaded) r.load();
      r.draw(null, m);
      r.k(r.book.find(m.id));
      assert.equal(r.cards.get(HEST), "m-old", "loaded " + loaded);
      assert.equal(r.book.find(m.id).card, true);
    }
  },
  "K naar svaret kjem medan knappen er dim"() {
    const r = reader({ [HEST]: "" }), m = mark();
    r.draw(null, m);
    r.book.see(r.book.find(m.id)); // menyen syner Kort dimt
    r.load();
    assert.equal(r.book.find(m.id).card, true);
    r.k(r.book.find(m.id));
    assert.ok(r.cards.has(HEST));
  },
  "K paa eit ord utan merke held kortet"() {
    const r = reader({ [HEST]: "" }), m = mark();
    r.load();
    r.book.see(null);
    r.k(null, m);
    assert.ok(r.cards.has(HEST));
    assert.equal(r.book.find(m.id).card, true);
  },
  "K tek kortet naar knappen lyste"() {
    const r = reader({ [HEST]: "" }), m = mark();
    r.load();
    r.draw(null, m);
    r.book.see(r.book.find(m.id));
    r.k(r.book.find(m.id));
    assert.ok(!r.cards.has(HEST));
  },
  "K tvo gonger lagar kortet og tek det att"() {
    const r = reader(), m = mark();
    r.load();
    r.draw(null, m);
    r.k(r.book.find(m.id));
    assert.ok(r.cards.has(HEST));
    r.k(r.book.find(m.id));
    assert.ok(!r.cards.has(HEST));
  },
  "eit merke lyser ikkje for eit anna"() {
    const r = reader({ [HEST]: "" }), a = mark(), b = { ...mark(), from: 9 };
    r.load();
    r.draw(null, a);
    r.book.see(r.book.find(a.id));
    r.draw(null, b);
    r.k(r.book.find(b.id));
    assert.ok(r.cards.has(HEST));
  },
  "ny blyant paa eit merke som lyste, held paa det ein saag"() {
    const r = reader({ [HEST]: "" }), m = mark();
    r.load();
    r.draw(null, m);
    r.book.see(r.book.find(m.id));
    r.draw(r.book.find(m.id), null, 3);
    r.k(r.book.find(m.id));
    assert.ok(!r.cards.has(HEST));
  },
  "Z tek kortet K laga"() {
    const r = reader(), m = mark();
    r.load();
    r.draw(null, m);
    r.k(r.book.find(m.id));
    r.z();
    assert.ok(!r.cards.has(HEST));
    assert.equal(r.book.find(m.id).card, false);
  },
  "Z held eit kort som er eldre enn merket"() {
    for (const load of ["fyrst", "sidan", "aldri"]) {
      const r = reader({ [HEST]: "m-old" }), m = mark();
      if (load === "fyrst") r.load();
      r.draw(null, m);
      r.k(r.book.find(m.id));
      if (load === "sidan") r.load();
      r.z();
      r.z();
      assert.equal(r.cards.get(HEST), "m-old", load);
      assert.equal(r.book.all().length, 0, load);
    }
  },
  "eit kort fraa ordboki tel med ein gong"() {
    const r = reader(), m = mark();
    r.load();
    r.cards.set(HEST, "");
    r.book.replay({ type: "card.add", card: HEST });
    r.draw(null, m);
    assert.equal(r.book.find(m.id).card, true);
    r.k(r.book.find(m.id));
    r.z();
    assert.ok(r.cards.has(HEST));
  },
  "eit merkt stykke tek kortet sitt med seg"() {
    const r = reader(), m = mark("Hest og hund");
    r.load();
    r.draw(null, m);
    r.k(r.book.find(m.id));
    assert.equal(r.cards.size, 1);
    r.book.change([[r.book.find(m.id), null]]).forEach((e) => {
      if (e.type === "card.remove") r.cards.delete(e.card);
    });
    assert.equal(r.cards.size, 0);
  },
};

let bad = 0;
for (const [name, run] of Object.entries(tests)) {
  try {
    run();
  } catch (e) {
    bad++;
    console.log("FAIL " + name + "\n" + e.message);
  }
}
console.log(Object.keys(tests).length + " tests, " + bad + " failed");
process.exitCode = bad ? 1 : 0;
