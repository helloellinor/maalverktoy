// Rekneskapen yver merki i ei bok og korti til ordi i henne, utan sida:
// highlights.js syner det, og testdata/marks_test.mjs prøver det i node.
//
// Eit ordkort er eldre enn merket like ofte som det er laga av det. So
// tri ting gjeld:
// – K tek eit kort burt berre naar lesaren saag at det var der.
// – Z tek berre med seg eit kort som nettupp det merket gav.
// – Eit nytt merke paa eit ord som hev kort, syner det med ein gong.
function markBook(book, cardEvent) {
  "use strict";
  const WORD = /^[\p{L}ſ]+(?:[-'’][\p{L}ſ]+)*$/u; // som reOrd i kort.go
  // Slagi i loggen, etter streken. Eit merke fraa fyrr hev «».
  const KINDS = { 1: "quote", 2: "typo", 3: "vocabulary", 4: "unclear" };

  let marks = [];         // eit merke vert aldri endra, berre bytt
  let cards = new Map();  // ordkort -> merket det kom av, eller ""
  let bookmarks = [];     // bokmerki, kvart med staden det vart sett
  let known = false;      // tenaren hev sagt kva kort som finst
  let undo = [];
  let saw = { id: "", card: false }; // det lesaren sist saag um eit merke

  const find = (id) => marks.find((m) => m.id === id);
  const isWord = (m) => WORD.test(m.text);
  const cardId = (m) => isWord(m)
    ? "word:" + book + ":" + m.text.toLowerCase()
    : "passage:" + book + ":" + m.id;
  const sameSpot = (a, b) => a.block === b.block && a.from === b.from &&
    a.last === b.last && a.to === b.to;

  // see hugsar um knappen for kortet lyste daa lesaren saag merket m.
  function see(m) { saw = { id: m ? m.id : "", card: !!m && m.card }; }
  const sawCard = (m) => !!m && m.card && saw.id === m.id && saw.card;

  // between er hendingane som gjer merket was til want. null er inkje
  // merke. Eit ordkort stend naar merket fer.
  function between(was, want, undoing) {
    const m = want || was, out = [];
    const event = (type, more) => out.push({ type, book, mark: m.id, ...more });
    const drop = () => {
      const id = cardId(was);
      if (undoing && isWord(was) && !(known && cards.get(id) === was.id)) {
        return;
      }
      out.push({ type: "card.remove", card: id });
    };
    if (!want) {
      if (was.card && (undoing || !isWord(was))) drop();
      event("mark.delete");
      return out;
    }
    const had = was || {};
    if (!was || was.n !== want.n || !sameSpot(was, want) ||
      (had.kind || "") !== (want.kind || "") || !had.done !== !want.done) {
      // Det som vantar i hendingi, held fram som det var i loggen.
      const kind = want.kind || had.kind && "none";
      event("mark.set", { part: "a" + (m.part + 1), block: m.block,
        from: m.from, ...(m.last !== m.block && { last: m.last }), to: m.to,
        n: m.n, text: m.text, ...(kind && { kind }),
        ...((want.done || had.done) && { done: !!want.done }) });
    }
    if ((was ? was.note : "") !== want.note) {
      event("note.set", { text: want.note });
    }
    if (want.card && !(was && was.card)) {
      if (was || !cards.has(cardId(want))) out.push(cardEvent(want));
    } else if (!want.card && was && was.card) {
      drop();
    }
    return out;
  }

  // replay flyttar merki eitt steg fram, som State.Apply i drill.
  function replay(e) {
    const old = find(e.mark);
    const put = (id, more) => {
      marks = marks.map((m) => m.id === id ? { ...m, ...more } : m);
    };
    if (e.type === "mark.set") {
      // Ny strek utan slag paa eit merke som hev eitt: slaget fylgjer
      // streken, og merket kjem i lista att.
      const turned = !e.kind && old && old.kind && old.n !== e.n &&
        KINDS[e.n];
      const m = { id: e.mark, n: e.n, part: parseInt(e.part.slice(1), 10) - 1,
        block: e.block, from: e.from || 0, last: e.last || e.block, to: e.to,
        text: e.text, note: old ? old.note : "",
        kind: e.kind === "none" ? ""
          : e.kind || turned || old && old.kind || "",
        done: e.done === undefined ? !turned && !!old && !!old.done
          : e.done };
      m.card = cards.has(cardId(m)) || !!old && old.card;
      if (old) put(e.mark, m);
      else marks = marks.concat(m);
    } else if (e.type === "mark.delete") {
      marks = marks.filter((m) => m.id !== e.mark);
    } else if (e.type === "note.set" && old) {
      put(e.mark, { note: e.text });
    } else if (e.type === "bookmark.set" || e.type === "bookmark.delete") {
      const from = e.from || 0, id = bookmarkId(e.block, from);
      bookmarks = bookmarks.filter((b) => b.id !== id);
      if (e.type === "bookmark.set") {
        bookmarks = bookmarks.concat({ id, block: e.block, from,
          here: e.block, offset: from, text: e.text || "",
          part: parseInt(e.part.slice(1), 10) - 1 });
      }
    } else if (e.type === "card.add" || e.type === "card.remove") {
      const add = e.type === "card.add";
      if (!add) cards.delete(e.card);
      else if (!cards.has(e.card)) cards.set(e.card, e.mark || "");
      marks.filter((m) => cardId(m) === e.card).forEach((m) =>
        put(m.id, { card: add }));
    }
  }

  // change gjer kvart par [was, want] til hendingar, og svarar med deim.
  function change(pairs, undoing) {
    if (!undoing) undo.push(pairs.map(([was, want]) => [want, was]));
    const events = pairs.flatMap(([was, want]) =>
      between(was, want, undoing));
    events.forEach(replay);
    return events;
  }

  // Eit bokmerke heiter etter staden, so det same vert aldri sett tvo
  // gonger. Same namnet som bookmarkId i highlights.go.
  const bookmarkId = (block, from) =>
    "bookmark:" + book + ":" + block + ":" + from;

  // bookmark tek burt bokmerki off og set bokmerki on.
  function bookmark(off, on, undoing) {
    if (!undoing) undo.push({ off: on, on: off });
    const event = (type, b, more) => ({ type, book,
      part: "a" + (b.part + 1), block: b.block, from: b.from, ...more });
    const events = off.map((b) => event("bookmark.delete", b))
      .concat(on.map((b) => event("bookmark.set", b, { text: b.text })));
    events.forEach(replay);
    return events;
  }

  // draw strekar merket on, eller det nye merket m, med blyant n; same
  // blyanten ein gong til tek streken burt. Streken segjer kva slag det er.
  function draw(on, m, n) {
    const now = { n, kind: KINDS[n], done: false };
    const want = !on ? { ...m, ...now } : on.n === n ? null
      : { ...on, ...now };
    const card = sawCard(on);
    const events = change([[on || null, want]]);
    saw = { id: want ? want.id : "", card };
    return events;
  }

  // card slær kortet av eller paa. Lyste ikkje knappen, vil lesaren hava
  // eit kort, um det so finst eit fraa fyrr.
  function card(on, m) {
    const off = sawCard(on), now = on || m;
    saw = { id: now.id, card: !off };
    if (on && on.card !== off) return [];
    return change([[on || null, { ...now, card: !off }]]);
  }

  // carded strekar m naar ordboki hev laga kort av det. card er ordkortet,
  // um det var eit. Z tek streken att, og let kortet standa.
  function carded(card, m) {
    if (card) replay({ type: "card.add", card });
    if (!m || marks.some((o) => sameSpot(o, m))) return [];
    return draw(null, m, m.n);
  }

  // back angrar det siste, og er null naar det ikkje er meir.
  function back() {
    const last = undo.pop();
    if (last && last.off) return bookmark(last.off, last.on, true);
    return last ? change(last, true) : null;
  }

  // load tek det tenaren veit, og legg paa det som ikkje er sendt enno.
  // Ei side som er lagra fyrr cards kom til, segjer ikkje kva kort som
  // finst; daa er known usann.
  function load(got, waiting) {
    if (got) {
      marks = got.marks;
      bookmarks = got.bookmarks || [];
      known = !!got.cards;
      cards = new Map(Object.entries(got.cards || {}));
    }
    waiting.forEach((e) => {
      if (e.book === book || e.type === "card.remove") replay(e);
    });
  }

  return { all: () => marks, bookmarks: () => bookmarks, bookmark, find, cardId, isWord, sameSpot, see, replay,
    change, draw, card, carded, back, load, kindOf: (n) => KINDS[n] };
}
if (typeof module === "object") module.exports = markBook;
