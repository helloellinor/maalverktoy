// Merki: vel nokre ord og trykk 1–4, so vert dei streka under. N gjev ei
// note i margen, K eit kort, X tek merket burt, Z angrar, Escape slepper.
// Eit trykk i den høgre margen set eit bokmerke ved lina, og eit trykk til
// tek det burt.
// Kvar notane ligg, stend i notes.js.
// Høgreklikk paa eit ord eller paa det valde syner det same som ein meny.
//
// Tastane verkar berre naar ord er valde, naar eit merke er teke, eller
// rett etter at det vart gjort. Kvar ting ein gjer, er ei hending i
// loggen (SPEC.md) og gjeng gjenom offline.js, so alt verkar utan nett.
// Kva ei hending gjer med merki og korti, stend i marks.js.
//
// Strekane er teikna med CSS Custom Highlight, so teksten i sida er den
// same med og utan. Berre knappen til noti og korttiknet er sette inn,
// utan tekst i seg.
//
// Ein stad i teksten er blokki og plassen i henne, talde som i SPEC.md.
(() => {
  "use strict";

  // «Merke», «Merknad» og «Bokmerke» hev brukaren valt; «Tak burt» er
  // arbeidsnamn.
  const WORDS = { contents: "Innhald", marks: "Merke", mark: "Merke",
    note: "Merknad", card: "Kort", remove: "Tak burt",
    bookmark: "Bokmerke" };

  const line = document.getElementById("linja");
  if (!line || !window.CSS || !CSS.highlights || !window.Highlight) return;

  const base = document.querySelector('meta[name="grunn"]').content;
  // Namni paa slagi stend berre i markkinds.go. Ei gøymd sida kann vera
  // eldre enn dei.
  const NAMES = new Map(JSON.parse((document.querySelector(
    'meta[name="mark-kinds"]') || { content: "[]" }).content)
    .map((k) => [k.kind, k.name]));
  const BOOK = line.dataset.bok;
  const KINDS = [1, 2, 3, 4];
  const LONGEST = 3000;   // teikn i eitt merke; ei hending hev 16 kB
  const CUE = 400;        // teikn paa kvar sida av holet i eit kort
  const DOT = 15;         // px breidd paa knappen til noti
  const LINE = 32;        // px, umlag høgdi paa ei line
  const ID = /^a\d+\.b\d+$/;
  const LETTER = /[\p{L}\p{N}]/u;
  const coarse = matchMedia("(pointer: coarse)");

  let sheet = null, part = 0;
  let parts = [];       // adressone til delane
  let drawn = new Map(); // merke -> bitane det er teikna i
  let picked = "";      // merket ein hev trykt paa
  let fresh = "";       // merket ein nett gjorde
  let held = null;      // det valde, medan knappane syner
  let near = null;      // der ein trykte sist, i sida
  let writing = null;   // merket ein skriv note til
  let only = 0;         // lista syner berre dette slaget
  let edits = 0;        // kor mange hendingar sida hev gjort

  let loaded = false;   // tenaren hev svara, eller er ikkje aa naa

  const column = noteColumn(firstLine, light, (k) => NAMES.get(k) || "");
  const ledger = markBook(BOOK, cardEvent);
  const lineName = (n) => NAMES.get(ledger.kindOf(n)) || WORDS.mark + " " + n;
  const { find, cardId, isWord, sameSpot } = ledger;
  const marks = ledger.all; // alle merki i boki

  // ---- Teksten i ei blokk -------------------------------------------

  const TABLE = ".tabell, .oppsett";
  const NOT_TEXT = ".tal, .talar, .nr, .stikkord, .mark-sign, " +
    ".note-dot, .bookmark, .heading-label";

  // nameOf er id-en til blokki e er, eller "".
  function nameOf(e) {
    if (e.dataset.of && ID.test(e.dataset.of)) return e.dataset.of;
    if (ID.test(e.id)) return e.id;
    return e.matches(".strofepar, td, th, caption, figcaption") ? ""
      : e.dataset.b || "";
  }

  // blocks er blokkene paa arket, utan kopien rifta gjer.
  function blocks() {
    return sheet ? Array.from(sheet.querySelectorAll("[id], [data-b]"))
      .filter((e) => nameOf(e) && !e.closest(".rift, .riftkopi")) : [];
  }

  // twin er den same blokki i kopien under rifta.
  function twin(id) {
    const k = sheet.querySelector(".riftkopi");
    return k && [k, ...k.querySelectorAll("[data-of], [data-b]")]
      .find((e) => nameOf(e) === id);
  }

  const sideOf = (e) => {
    const s = e.closest(".strofepar .side");
    return s ? s.lang : "";
  };

  // read er teksten i blokki slik modellen hev honom, og kvar i treet
  // kvart teikn stend (null: eit skilje utan teikn i sida).
  function read(block) {
    const at = [];
    let text = "", room = true;
    const add = (c, node, i) => {
      text += c;
      at.push(node ? { node, i } : null);
    };
    const gap = (c) => { add(c); room = true; };
    const walk = (n) => {
      if (n.nodeType === 3) {
        const s = n.nodeValue;
        for (let i = 0; i < s.length; i++) {
          if (!/[ \t\r\n\f]/.test(s[i])) {
            add(s[i], n, i);
            room = false;
          } else if (!room) {
            add(" ", n, i);
            room = true;
          }
        }
      } else if (n.nodeType === 1 && !n.matches(NOT_TEXT)) {
        if (n.matches("br")) gap("\n");
        else if (n.matches("img, .notemerke")) room = false;
        else n.childNodes.forEach(walk);
      }
    };
    if (block.matches(TABLE)) {
      block.querySelectorAll("caption").forEach(walk);
      if (text) gap("\n");
      block.querySelectorAll("tr").forEach((r) => {
        Array.from(r.cells).forEach((c) => {
          room = true;
          walk(c);
          gap("\t");
        });
        gap("\n");
      });
    } else if (block.matches(".replikk")) {
      block.querySelectorAll(".tale > p").forEach((p, i) => {
        if (i) gap("\n");
        walk(p);
      });
    } else {
      walk(block);
    }
    return { text, at };
  }

  function rangeOf(r, from, to) {
    let a = from, z = Math.min(to, r.at.length) - 1;
    while (a <= z && !r.at[a]) a++;
    while (z >= a && !r.at[z]) z--;
    if (a > z) return null;
    const range = document.createRange();
    range.setStart(r.at[a].node, r.at[a].i);
    range.setEnd(r.at[z].node, r.at[z].i + 1);
    return range;
  }

  // letters er berre bokstavar og tal, og kvar i teksten dei stend, so
  // teiknsetjing, mellomrom og versalar ikkje skil det som er same ordi.
  function letters(s) {
    const at = [];
    let text = "", i = 0;
    for (const c of s) {
      if (LETTER.test(c)) {
        const low = c === "ſ" ? "s" : c.toLowerCase();
        text += low;
        for (let k = 0; k < low.length; k++) {
          at.push(i + Math.min(k, c.length - 1));
        }
      }
      i += c.length;
    }
    return { text, at };
  }

  // span er blokkene fraa a til z. I eit tvimaalt dikt gjeld berre det
  // maalet merket er paa.
  function span(all, a, z) {
    const lang = sideOf(all[a]) || sideOf(all[z]);
    return all.slice(a, z + 1).filter((e) => {
      const own = sideOf(e);
      return !lang || !own || own === lang;
    });
  }

  // locate er bitane av merket: blokki, teksten hennar, fraa og til.
  function locate(m, all) {
    const names = all.map(nameOf);
    const a = names.indexOf(m.block), z = names.indexOf(m.last);
    if (m.loose || a < 0 || z < a) return [];
    const own = span(all, a, z);
    const bits = own.map((el, i) => {
      const r = read(el);
      return { el, r, from: i ? 0 : m.from,
        to: i < own.length - 1 ? r.text.length : m.to };
    });
    const want = letters(m.text).text;
    if (letters(bits.map((b) => b.r.text.slice(b.from, b.to)).join("\n"))
      .text === want) return bits;
    // Sida er ei onnor enn den tenaren leita i: finn ordi i blokki.
    if (bits.length > 1 || !want) return [];
    const l = letters(bits[0].r.text);
    let best = -1;
    for (let i = -1; (i = l.text.indexOf(want, i + 1)) >= 0;) {
      if (best < 0 || Math.abs(l.at[i] - m.from) <
        Math.abs(l.at[best] - m.from)) best = i;
    }
    if (best < 0) return [];
    return [{ ...bits[0], from: l.at[best],
      to: l.at[best + want.length - 1] + 1 }];
  }

  // ---- Teikna --------------------------------------------------------

  // wordEdge flyttar ein stad inne i eit ord ut til enden av ordet, so
  // eit teikn i sida aldri kløyver ordet for uppslaget.
  // Eit delingsmerke (.hyphen) stend inne i ordet.
  function wordEdge(r, i, step) {
    const next = step > 0 ? "nextSibling" : "previousSibling";
    const joined = (a, b) => a === b ||
      a[next]?.className === "hyphen" && a[next][next] === b;
    const same = (k) => r.at[k] && r.at[k - step] &&
      joined(r.at[k - step].node, r.at[k].node) && LETTER.test(r.text[k]);
    while (same(i + step)) i += step;
    return i;
  }

  function insert(place, after, el) {
    const { node, i } = place, at = after ? i + 1 : i;
    if (at <= 0) node.before(el);
    else if (at >= node.length) node.after(el);
    else node.splitText(at).before(el);
  }

  function sign(tag, cls, m) {
    const s = document.createElement(tag);
    s.className = cls;
    s.dataset.mark = m.id;
    return s;
  }

  function clearSigns() {
    document.querySelectorAll(".mark-sign, .note-dot, .bookmark").forEach((s) => {
      const p = s.parentNode;
      s.remove();
      p.normalize(); // uppslaget les ordet or éin tekstnode
    });
    document.querySelectorAll(".has-note").forEach((e) =>
      e.classList.remove("has-note"));
  }

  // dotAt er kvar i den vinstre margen knappen til noti stend, rekna fraa
  // vindauget. Ein tabell hev ingen stad til han; daa er det eit teikn
  // etter ordet, som naar lappen ligg i spalta.
  function dotAt(block) {
    if (block.closest(TABLE)) return null;
    const host = block.closest(".strofepar") || block;
    const edge = sheet.getBoundingClientRect().left;
    const margin = host.getBoundingClientRect().left - edge;
    return edge + Math.max(4, margin / 2 - DOT / 2);
  }

  // signs set inn knappen til noti og korttiknet. Kopien i rifta fær dei
  // same, so stigane rifta nyttar millom deim framleis stemmer.
  function signs() {
    const all = blocks();
    marks().forEach((m) => {
      if (!m.note && !m.card) return;
      const bits = locate(m, all);
      if (!bits.length) return;
      const first = bits[0], last = bits[bits.length - 1];
      const dot = m.note && !column.open() ? dotAt(first.el) : null;
      [[first, last], [twin(nameOf(first.el)), twin(nameOf(last.el))]]
        .forEach(([a, z], copy) => {
          if (z) endSign(m, copy ? z : z.el, last, dot === null);
          if (a && dot !== null) noteDot(m, copy ? a : a.el, first, dot);
        });
    });
    strips(all);
    stack();
  }

  // ---- Bokmerki -------------------------------------------------------
  // Remsa stend i den høgre margen og stikk ut or boki. Ho ligg i teksten
  // som knappen til noti, so ho fylgjer lina si naar rifta opnar seg.

  const BEGINNING = 80; // so mange teikn av lina vert med i loggen
  const placeOf = (b) => ({ ...b, block: b.here, from: b.offset,
    last: b.here, to: b.offset + b.text.length });

  function strips(all) {
    ledger.bookmarks().forEach((b) => {
      const bit = locate(placeOf(b), all)[0];
      if (!bit) return;
      [bit.el, twin(nameOf(bit.el))].forEach((el) => {
        if (el) strip(b, el, bit.from);
      });
    });
  }

  function strip(b, el, from) {
    const r = read(el), s = document.createElement("button");
    s.type = "button";
    s.className = "bookmark";
    s.dataset.bookmark = b.id;
    s.setAttribute("aria-label", WORDS.bookmark + ": " + b.text);
    let i = from;
    while (i < r.at.length && !r.at[i]) i++;
    if (!el.closest(TABLE)) el.classList.add("has-note");
    if (r.at[i]) {
      insert(r.at[LETTER.test(r.text[i]) ? wordEdge(r, i, 1) : i], true, s);
    } else {
      el.prepend(s); // eit bilete
    }
    s.style.left = "0px";
    const box = s.getBoundingClientRect();
    const out = parseFloat(getComputedStyle(s).getPropertyValue("--out"));
    s.style.left = Math.round(sheet.getBoundingClientRect().right + out -
      box.width - box.left) + "px";
  }

  // lineAt er lina ved høgdi y i vindauget: blokki, det fyrste ordet som
  // byrjar paa henne, dei fyrste ordi, og midten av henne.
  function lineAt(y) {
    const box = document.createRange();
    let best = null, least = LINE;
    blocks().forEach((el) => {
      box.selectNodeContents(el);
      const r = box.getBoundingClientRect();
      const d = Math.max(r.top - y, y - r.bottom, 0);
      if (r.height && d < least) { best = el; least = d; }
    });
    if (!best) return null;
    const r = read(best), char = document.createRange();
    const middles = r.at.map((p, i) => {
      if (!p || !LETTER.test(r.text[i])) return NaN;
      char.setStart(p.node, p.i);
      char.setEnd(p.node, p.i + 1);
      const c = char.getClientRects()[0];
      return c ? (c.top + c.bottom) / 2 : NaN;
    });
    let middle = NaN;
    middles.forEach((m) => {
      if (!(Math.abs(middle - y) <= Math.abs(m - y)) && !isNaN(m)) middle = m;
    });
    const here = { part, block: nameOf(best), from: 0, text: "" };
    if (isNaN(middle)) return { ...here, middle: y };
    const on = (i) => Math.abs(middles[i] - middle) < LINE / 3;
    const first = middles.findIndex((m, i) => on(i));
    // Er det fyrste ordet delt fraa lina yver, gjeld det neste.
    let from = first;
    while (from < middles.length && (!on(from) ||
      from && LETTER.test(r.text[from - 1]))) from++;
    if (from === middles.length) from = first;
    let text = r.text.slice(from, from + BEGINNING + 1).split("\n")[0];
    if (text.length > BEGINNING) {
      text = text.slice(0, Math.max(text.lastIndexOf(" "), 0) || BEGINNING);
    }
    return { ...here, from, text: text.trimEnd(), middle };
  }

  // toggle set eit bokmerke ved lina, eller tek burt det som stend der.
  function toggle(line) {
    const there = Array.from(sheet.querySelectorAll(".bookmark"))
      .filter((s) => {
        const r = s.getBoundingClientRect();
        return Math.abs((r.top + r.bottom) / 2 - line.middle) < LINE / 2;
      }).map((s) => s.dataset.bookmark);
    const off = ledger.bookmarks().filter((b) => there.includes(b.id));
    send(ledger.bookmark(off, off.length ? [] : [line]));
  }

  // inMargin: trykket er til høgre for skrifti, paa arket eller permen.
  function inMargin(e) {
    if (!sheet || !(e.target.closest(".volume") || e.target === sheet) ||
      e.target.closest("a, button, .rift, .fliser, .note-slip, .folio")) {
      return false;
    }
    const r = sheet.getBoundingClientRect();
    return e.clientX > r.right -
      parseFloat(getComputedStyle(sheet).paddingRight) + 2 &&
      e.clientY > r.top && e.clientY < r.bottom;
  }

  // Er noko ope eller valt, let trykket det berre att.
  let busy = false;
  document.addEventListener("pointerdown", () => {
    busy = !pill.hidden || !!writing || !!waiting || !!chosen() ||
      !!document.querySelector(".spine[open]") ||
      !!window.Rift && Rift.open();
  }, true);
  document.addEventListener("click", (e) => {
    const s = e.target.closest(".bookmark");
    if (s) {
      const r = s.getBoundingClientRect();
      toggle({ middle: (r.top + r.bottom) / 2 });
    } else if (!busy && !e.defaultPrevented && inMargin(e)) {
      const line = lineAt(e.clientY);
      if (line) toggle(line);
    }
  });

  // notches er eit raudt hakk paa ryggen for kvart bokmerke. Eit som ikkje
  // er sendt enno, reknar sida sjølv ut.
  function notches() {
    line.querySelectorAll("b").forEach((b) => b.remove());
    let sizes = null;
    ledger.bookmarks().forEach((b) => {
      let share = b.share;
      if (share === undefined && b.part === part && sheet) {
        sizes = sizes || blocks().map((e) => [nameOf(e),
          read(e).text.length]);
        const n = sizes.findIndex(([id]) => id === b.here);
        const sum = (a) => a.reduce((t, [, size]) => t + size, 0);
        share = (+line.dataset.before + +line.dataset.part *
          sum(sizes.slice(0, Math.max(0, n))) / (sum(sizes) || 1)) /
          (+line.dataset.all || 1);
      }
      if (share === undefined || b.loose) return;
      const notch = document.createElement("b");
      notch.style.left = (100 * share).toFixed(2) + "%";
      line.append(notch);
    });
  }

  function endSign(m, el, bit, plain) {
    if (!m.card && !(m.note && plain)) return;
    const r = read(el);
    let i = Math.min(bit.to, r.at.length) - 1;
    while (i > bit.from && !r.at[i]) i--;
    if (!r.at[i]) return;
    const s = sign("span", "mark-sign", m);
    s.setAttribute("aria-label", m.note || WORDS.card);
    s.setAttribute("role", "note");
    s.classList.toggle("card", m.card);
    s.classList.toggle("noted", !!m.note && plain);
    insert(r.at[LETTER.test(r.text[i]) ? wordEdge(r, i, 1) : i], true, s);
  }

  function noteDot(m, el, bit, left) {
    const r = read(el);
    let i = bit.from;
    while (i < bit.to && !r.at[i]) i++;
    if (!r.at[i]) return;
    const s = sign("button", "note-dot", m);
    s.type = "button";
    const name = NAMES.get(m.kind);
    if (name) s.dataset.kind = m.kind;
    s.setAttribute("aria-label", WORDS.note + (name ? ": " + name : ""));
    el.classList.add("has-note");
    // Etter det fyrste ordet: fyre det kunde han hamna paa lina yver.
    insert(r.at[LETTER.test(r.text[i]) ? wordEdge(r, i, 1) : i], true, s);
    const host = s.offsetParent; // null i eit maal som ikkje syner
    if (host) {
      s.style.left = Math.round(left - host.getBoundingClientRect().left) +
        "px";
    }
  }

  // stack flyttar ein knapp ned naar den fyre tek plassen hans. Er rifta
  // open, vik ein knapp ho vilde skjera av, upp, so han stend heil attmed
  // lina si; berre den eine av originalen og kopien syner.
  function stack() {
    const all = Array.from(sheet ? sheet.querySelectorAll(".note-dot")
      : []);
    all.forEach((s) => {
      s.style.marginTop = s.style.visibility = "";
    });
    const rift = sheet && sheet.querySelector(".rift");
    const cut = rift ? rift.getBoundingClientRect().top : Infinity;
    sheet && sheet.querySelectorAll(".bookmark").forEach((s) => {
      s.style.visibility = "";
      if (window.Rift && !Rift.syner(s, s.getBoundingClientRect().top + 4)) {
        s.style.visibility = "hidden";
      }
    });
    const boxes = all.map((el) => {
      const { top, bottom } = el.getBoundingClientRect();
      return { el, top, bottom, down: 0 };
    }).filter((b) => {
      const shown = !window.Rift || Rift.syner(b.el, b.top + 4);
      if (!shown) b.el.style.visibility = "hidden";
      return shown;
    }).sort((a, b) => a.top - b.top);
    const above = boxes.filter((b) => b.top + 4 < cut);
    [above, boxes.slice(above.length)].forEach((group) => {
      let low = -Infinity;
      group.forEach((b) => {
        b.down = Math.max(0, low - b.top);
        low = b.bottom + b.down + 5;
      });
    });
    let floor = cut - 4;
    above.reverse().forEach((b) => {
      b.down = Math.min(b.down, floor - b.bottom);
      floor = b.top + b.down - 5;
    });
    boxes.forEach((b) => {
      if (b.down) b.el.style.marginTop = Math.round(b.down) + "px";
    });
  }

  function paint() {
    drawn = new Map();
    const groups = new Map(KINDS.map((k) => [k, []]));
    const all = blocks(), taken = [];
    marks().forEach((m) => {
      const out = [];
      locate(m, all).forEach((b) => {
        const copy = twin(nameOf(b.el));
        [[b.el, b.r], copy && [copy, read(copy)]].forEach((v) => {
          const range = v && rangeOf(v[1], b.from, b.to);
          if (range) out.push({ el: v[0], range, copy: v[0] === copy });
        });
      });
      if (!out.length) return;
      drawn.set(m.id, out);
      out.forEach((b) => {
        groups.get(m.n).push(b.range);
        if (m.id === picked) taken.push(b.range);
      });
    });
    groups.forEach((ranges, k) => {
      CSS.highlights.set("pencil-" + k, new Highlight(...ranges));
    });
    if (menu && held) taken.push(held.live);
    CSS.highlights.set("picked", new Highlight(...taken));
    light("");
  }

  function draw() {
    if (waiting && !find(waiting)) rest();
    clearSigns();
    slips();
    signs();
    paint();
    column.lay();
    list();
    notches();
    document.querySelectorAll(".rift .note-slip").forEach((s) => {
      const m = find(s.dataset.mark), t = s.querySelector(".note-text");
      if (!t) return; // ein skriv paa han
      if (m && m.note) {
        t.textContent = m.note;
        column.dress(s, m);
      } else {
        s.remove();
      }
    });
  }

  // ---- Lappane -------------------------------------------------------

  // firstLine er den fyrste lina av merket som syner.
  function firstLine(id) {
    for (const b of drawn.get(id) || []) {
      for (const r of b.range.getClientRects()) {
        if (r.width && (!window.Rift ||
          Rift.syner(b.el, (r.top + r.bottom) / 2))) {
          return { top: r.top, bottom: r.bottom, left: r.left,
            right: r.right, edge: textEdge(b.el, r) };
        }
      }
    }
    return null;
  }

  // textEdge er der skrifti i blokki byrjar til vinstre.
  function textEdge(el, r) {
    const css = getComputedStyle(el);
    return Math.min(r.left, el.getBoundingClientRect().left +
      (css.display === "inline" ? 0 : parseFloat(css.paddingLeft)));
  }

  // light lyser upp ordet til lappen id, eller til den som er framme.
  function light(id) {
    const open = document.querySelector(".rift.open .note-slip");
    const ranges = (drawn.get(id || column.tied() ||
      open && open.dataset.mark) || []).map((b) => b.range);
    const h = new Highlight(...ranges);
    h.priority = 1; // yver «picked»
    CSS.highlights.set("linked", h);
  }

  // slips legg lappane i spalta. Fyrr merki er komne, held ho romet ope i
  // ein del som hadde notar sist, so boki ikkje flytter seg.
  function slips() {
    const all = blocks(), id = writing ? writing.id : "";
    const noted = sheet ? sorted().filter((m) => m.part === part &&
      (m.note || m.id === id) && locate(m, all).length) : [];
    const key = "noted:" + BOOK + ":" + part;
    let expect = false;
    try {
      if (!loaded) expect = !!localStorage.getItem(key);
      else if (noted.some((m) => m.note)) localStorage.setItem(key, 1);
      else localStorage.removeItem(key);
    } catch (e) { /* inkje lager */ }
    column.show(sheet, noted.map((m) => {
      const b = all.find((e) => nameOf(e) === m.block);
      return { m, lang: b && sideOf(b) || sheet.lang ||
        document.documentElement.lang };
    }), id, expect, loaded);
  }

  // reveal rullar til ordet naar det er utanfor vindauget: mjukt naar det
  // er nære, og beint dit naar det er langt.
  function reveal(id) {
    const r = firstLine(id);
    if (!r) return;
    const bar = document.querySelector(".hylletopp");
    if (r.top >= Math.max(0, bar.getBoundingClientRect().bottom) + 24 &&
      r.bottom <= innerHeight - 60) return;
    const d = r.top - innerHeight / 3;
    const soft = Math.abs(d) < 1.5 * innerHeight &&
      !matchMedia("(prefers-reduced-motion: reduce)").matches;
    document.dispatchEvent(new Event("jump"));
    scrollBy({ top: d, behavior: soft ? "smooth" : "auto" });
  }

  // ---- Det som er valt -----------------------------------------------

  // inside er bolken av teksten som ligg inne i utvalet.
  function inside(range, r) {
    const cmp = (i, d) => range.comparePoint(r.at[i].node, r.at[i].i + d);
    let from = 0, to = r.at.length;
    while (from < to && !(r.at[from] && cmp(from, 0) >= 0)) from++;
    while (to > from && !(r.at[to - 1] && cmp(to - 1, 1) <= 0)) to--;
    while (from < to && /\s/.test(r.text[from])) from++;
    while (to > from && /\s/.test(r.text[to - 1])) to--;
    return { from, to };
  }

  function chosen() {
    const s = getSelection();
    return s.rangeCount && !s.isCollapsed ? spot(s.getRangeAt(0)) : null;
  }

  // spot er staden live dekkjer, i blokker og teikn.
  function spot(live) {
    if (!sheet || !live.intersectsNode(sheet) ||
      live.toString().length > LONGEST) return null;
    const inRift = (n) => (n.nodeType === 1 ? n : n.parentElement)
      .closest(".rift");
    if (inRift(live.startContainer) || inRift(live.endContainer)) return null;
    const range = window.Rift ? Rift.original(live) : live;
    const hit = blocks().filter((e) => range.intersectsNode(e))
      .map((el) => {
        const r = read(el);
        return { el, text: r.text, ...inside(range, r) };
      }).filter((b) => b.to > b.from);
    if (!hit.length) return null;
    const own = span(hit.map((b) => b.el), 0, hit.length - 1);
    const bits = hit.filter((b) => own.includes(b.el));
    const last = bits[bits.length - 1];
    const text = bits.map((b) => b.text.slice(b.from, b.to)).join("\n");
    return LETTER.test(text) ? { block: nameOf(bits[0].el),
      from: bits[0].from, last: nameOf(last.el), to: last.to, text,
      range: range.cloneRange(), live: live.cloneRange() } : null;
  }

  // touching er merki som ligg heilt eller delvis i det valde.
  function touching(c) {
    return marks().filter((m) => (drawn.get(m.id) || []).some((b) => !b.copy &&
      c.range.compareBoundaryPoints(Range.START_TO_END, b.range) > 0 &&
      c.range.compareBoundaryPoints(Range.END_TO_START, b.range) < 0));
  }

  // ---- Endringar ------------------------------------------------------

  function newId() {
    return "m-" + Array.from(crypto.getRandomValues(new Uint8Array(6)),
      (b) => b.toString(16).padStart(2, "0")).join("");
  }

  // send legg hendingane i loggen, og teiknar det som vart av deim.
  function send(events) {
    edits++;
    events.forEach((e) => Fraakopla.hending(e).then((sent) => {
      if (sent) refresh();
    }));
    draw();
  }

  // cardEvent er kortet av merket: setningi eller strofa ikring, og kvar
  // i henne ordi stend. Er heile setningi merkt, kjem ho fyre med, so det
  // er noko aa hugsa etter.
  function cardEvent(m) {
    const all = blocks(), bits = locate(m, all);
    let text = m.text, from = 0, to = text.length, verse = false;
    if (bits.length) {
      let a = all.indexOf(bits[0].el);
      let z = all.indexOf(bits[bits.length - 1].el);
      const isVerse = (e) => !!e && e.matches(".vers");
      verse = isVerse(all[a]) || !!all[a].querySelector(".vers");
      if (isVerse(all[a])) { // kvar line er ei blokk; tak heile strofa
        const lang = sideOf(all[a]);
        const joins = (e) => isVerse(e) && sideOf(e) === lang;
        while (!all[a].matches(".strofe") && joins(all[a - 1])) a--;
        while (joins(all[z + 1]) && !all[z + 1].matches(".strofe")) z++;
      } else if (bits[0].from === 0 && a) {
        a--; // setningi fyre kann standa i avsnittet fyre
      }
      const own = span(all, a, z);
      text = "";
      own.forEach((e, i) => {
        const t = read(e).text;
        if (i) text += "\n";
        if (e === bits[0].el) from = text.length + bits[0].from;
        if (e === bits[bits.length - 1].el) {
          to = text.length + bits[bits.length - 1].to;
        }
        text += t;
      });
    }
    let start = 0, end = text.length;
    if (!verse) {
      const stops = Array.from(text.matchAll(/[.!?]["»”’)]*\s+|\n/g));
      const starts = stops.map((s) => s.index + s[0].length)
        .filter((i) => i <= from);
      const stop = stops.find((s) => s.index >= to - 1);
      start = starts.pop() || 0;
      if (stop) end = stop.index + stop[0].trimEnd().length;
      if (!LETTER.test(text.slice(start, from) + text.slice(to, end))) {
        start = starts.pop() || 0;
      }
    }
    if (from - start > CUE) start = text.indexOf(" ", from - CUE) + 1;
    if (start > from || start < 0) start = from;
    if (end - to > CUE) end = Math.max(to, text.lastIndexOf(" ", to + CUE));
    end = Math.max(end, to);
    const form = text.slice(from, to), cut = text.slice(start, end);
    const e = { type: "card.add", card: cardId(m), book: BOOK,
      part: "a" + (m.part + 1), block: m.block, mark: m.id, form };
    return isWord(m)
      ? { ...e, kind: "word", answer: form.toLowerCase(),
        text: cut.replace(/\s*\n\s*/g, verse ? " / " : " ") }
      : { ...e, kind: "passage", answer: "yes", text: cut, n: from - start };
  }

  // ---- Tastane --------------------------------------------------------

  function lastKind() {
    try { return +localStorage.getItem("pencil") || 1; } catch (e) { return 1; }
  }

  function make(c, n) {
    return { id: newId(), n, part, block: c.block, from: c.from,
      last: c.last, to: c.to, text: c.text, note: "", card: false,
      kind: ledger.kindOf(n), done: false };
  }

  // explain slær upp det merkte som eitt uttrykk, naar lesaren hev sagt at
  // det er uklaart. Eit langt stykke finst ikkje i noko ordbok.
  function explain(id) {
    const m = find(id), b = m && (drawn.get(id) || []).filter((b) => !b.copy);
    if (m && m.kind === "unclear" && b.length === 1 && window.lookUpWords) {
      window.lookUpWords(b[0].range, m.text);
    }
  }

  // unclearAt er det uklaare merket under musa, so eit trykk paa det slær
  // upp heile uttrykket att (bibliotek.js).
  window.unclearAt = (e) => {
    const m = find(markAt(e)), all = m && drawn.get(m.id) || [];
    const b = all.find((b) => b.el.contains(e.target));
    return b && m.kind === "unclear" && m.block === m.last
      ? { range: b.range, text: m.text } : null;
  };

  function hide() {
    pill.hidden = true;
    menu = false;
    held = null;
    picked = "";
  }

  function letGo() {
    finish(true);
    hide();
    column.release();
    fresh = "";
    paint();
  }

  // act gjer det tasten segjer, og svarar um han galdt noko.
  function act(key) {
    const waited = rest();
    const c = menu ? held : chosen() || held;
    const on = c ? marks().find((m) => sameSpot(m, c)) : find(picked || fresh);
    if (key === "Escape") {
      if (waited && !c) return true;
      if (!c && pill.hidden && !column.tied()) { fresh = ""; return false; }
      getSelection().removeAllRanges();
      letGo();
      return true;
    }
    if (key === "z") {
      const events = ledger.back();
      if (!events) return false;
      hide();
      fresh = "";
      send(events);
      return true;
    }
    if (!c && !on) return false;
    const done = (m) => {
      if (c) {
        const r = c.live.getBoundingClientRect();
        near = { x: r.left + r.width / 2 + scrollX, y: r.top + scrollY };
      }
      if (c || menu) getSelection().removeAllRanges();
      hide();
      fresh = m ? m.id : "";
    };
    if (/^[1-4]$/.test(key)) {
      const n = +key;
      try { localStorage.setItem("pencil", n); } catch (e) { /* inkje */ }
      const m = on || make(c, n), events = ledger.draw(on, m, n);
      done(find(m.id));
      send(events);
      explain(m.id);
      if (!on && press && press.touch && isWord(m)) wait(m);
      return true;
    }
    if (key === "n" || key === "k") {
      const m = on || make(c, lastKind());
      done(m);
      if (key === "k") {
        send(ledger.card(on, m));
      } else {
        if (!on) send(ledger.draw(null, m, m.n));
        write(m.id);
      }
      return true;
    }
    if (key === "x" || key === "Backspace" || key === "Delete") {
      const gone = c ? touching(c) : [on];
      if (!gone.length) return false;
      done(null);
      send(ledger.change(gone.map((m) => [m, null])));
      return true;
    }
    return false;
  }

  document.addEventListener("keydown", (e) => {
    if (e.metaKey || e.ctrlKey || e.altKey || e.isComposing || e.repeat ||
      e.target.closest && e.target.closest("input, textarea, select")) return;
    const d = /^(?:Digit|Numpad)([1-4])$/.exec(e.code);
    const key = d ? d[1] : e.key.length === 1 ? e.key.toLowerCase() : e.key;
    if (d && openList() ? filter(+key) : act(key)) {
      e.preventDefault();
      e.stopImmediatePropagation(); // rifta under vert ståande
    }
  }, true);

  // ---- Lange merke med fingeren ---------------------------------------
  // Eit langt utval er tungt aa draga med ein finger. So naar ein strekar
  // eitt ord, ventar blyanten nedst paa sida, og det neste ordet ein
  // trykkjer paa, er enden paa merket. Imillom kann ein rulla. Eit trykk
  // paa blyanten let merket vera som det er.

  let waiting = ""; // merket blyanten ventar paa enden av
  const pencil = document.createElement("button");
  pencil.type = "button";
  pencil.hidden = true;
  document.body.append(pencil);

  function wait(m) {
    waiting = m.id;
    pencil.className = "knapp waiting-pencil n" + m.n;
    pencil.setAttribute("aria-label", lineName(m.n));
    pencil.innerHTML = swatch(m.n);
    pencil.hidden = false;
  }

  // rest legg blyanten burt, og segjer um han venta.
  function rest() {
    const was = !!waiting;
    waiting = "";
    pencil.hidden = true;
    return was;
  }
  pencil.addEventListener("click", rest);
  addEventListener("pagehide", rest);

  // reach strekar fram eller attende til ordet word. Er det for langt
  // burte eller paa den andre sida av ei tvimaalt bok, ventar blyanten.
  function reach(word) {
    const m = find(waiting);
    const own = m && (drawn.get(m.id) || []).find((b) => !b.copy);
    if (!own) { rest(); return; }
    const to = window.Rift ? Rift.original(word) : word;
    const end = blocks().find((e) => to.intersectsNode(e));
    if (!end || sideOf(end) !== sideOf(own.el)) return;
    const range = own.range.cloneRange();
    if (to.compareBoundaryPoints(Range.START_TO_START, range) < 0) {
      range.setStart(to.startContainer, to.startOffset);
    }
    if (to.compareBoundaryPoints(Range.END_TO_END, range) > 0) {
      range.setEnd(to.endContainer, to.endOffset);
    }
    const c = spot(range);
    if (!c) return;
    rest();
    if (sameSpot(m, c)) return;
    // Eit nytt merke, for kortet til ordet høyrer ikkje til det lange.
    const long = { ...make(c, m.n), kind: m.kind, note: m.note };
    fresh = long.id;
    send(ledger.change([[m, null], [null, long]]));
    explain(long.id);
  }

  // ---- Knappane -------------------------------------------------------

  const pill = document.createElement("div");
  pill.className = "mark-pill apparat";
  pill.lang = "nn";
  pill.setAttribute("role", "toolbar");
  pill.setAttribute("aria-label", WORDS.mark);
  pill.hidden = true;
  document.body.append(pill);
  let under = false; // knappane stend under det dei gjeld
  let menu = false;  // dei er opna med høgreklikk

  const hint = (key) => '<kbd aria-hidden="true">' + key + "</kbd>";
  function button(key, label, html, on) {
    return '<button type="button" class="knapp" data-key="' + key +
      '" aria-label="' + label + '"' +
      (on === undefined ? "" : ' aria-pressed="' + on + '"') + ">" + html +
      hint(key.toUpperCase()) + "</button>";
  }
  // swatch er eit stykke av streken sjølv.
  const swatch = (k) => '<span class="stroke pencil-' + k +
    '">' + "\u00a0".repeat(6) + "</span>";

  function buttons(m) {
    ledger.see(m);
    const word = (key, name, on) => button(key, name, name, on);
    pill.classList.remove("writing");
    pill.classList.toggle("menu", menu);
    pill.innerHTML = '<span class="byte">' + KINDS.map((k) =>
      button(String(k), lineName(k), swatch(k), !!m && m.n === k))
      .join("") + '</span><span class="byte">' + word("n", WORDS.note) +
      word("k", WORDS.card, !!m && m.card) +
      (m || menu && held && touching(held).length
        ? word("x", WORDS.remove) : "") + "</span>";
  }

  // anchor er det knappane stend attmed: det valde, eller den lina av
  // merket som er næmast der ein trykte.
  function anchor() {
    if (held) return held.live.getBoundingClientRect();
    const row = !drawn.has(picked) && openList() &&
      openList().querySelector('[data-row="' + CSS.escape(picked) + '"]');
    if (row) return row.getBoundingClientRect();
    let best = null, least = Infinity;
    (drawn.get(picked) || []).forEach((b) =>
      Array.from(b.range.getClientRects()).forEach((r) => {
        if (!r.width || window.Rift &&
          !Rift.syner(b.el, (r.top + r.bottom) / 2)) return;
        const x = near ? near.x - scrollX : r.left;
        const y = near ? near.y - scrollY : r.top;
        const d = Math.hypot(Math.max(r.left - x, 0, x - r.right),
          3 * Math.max(r.top - y, 0, y - r.bottom));
        if (d < least) { least = d; best = r; }
      }));
    return best;
  }

  // show syner knappane. Paa ein fingerskjerm hev systemet sin eigen
  // meny yver det valde, so der stend dei under.
  function show() {
    pill.hidden = false;
    const r = anchor();
    if (!r) { pill.hidden = true; return; }
    under = !!held && coarse.matches ||
      r.top - pill.offsetHeight - 12 < 0;
    follow();
  }

  // follow held knappane attmed det dei gjeld, for arket kann flytta seg
  // naar rifta og flisene opnar seg.
  let following = 0;
  function follow() {
    cancelAnimationFrame(following);
    if (pill.hidden) return;
    const r = anchor();
    if (r) {
      const w = pill.offsetWidth, h = pill.offsetHeight;
      const wide = document.documentElement.clientWidth;
      const x = Math.max(8, Math.min(wide - w - 8,
        r.left + r.width / 2 - w / 2));
      let y = under ? r.bottom + 10 : r.top - h - 10;
      if (r.top < innerHeight && r.bottom > innerHeight - h - 20 && under) {
        y = innerHeight - h - 12; // utvalet gjeng ut or vindauget
      }
      const left = Math.round(x + scrollX) + "px";
      const top = Math.round(y + scrollY) + "px";
      if (pill.style.left !== left) pill.style.left = left;
      if (pill.style.top !== top) pill.style.top = top;
    }
    following = requestAnimationFrame(follow);
  }

  // Trykket skal ikkje taka utvalet burt.
  pill.addEventListener("pointerdown", (e) => {
    if (!e.target.closest("textarea")) e.preventDefault();
  });
  pill.addEventListener("click", (e) => {
    e.stopPropagation(); // elles let bibliotek.js att rifta
    const b = e.target.closest("[data-key]");
    if (b) act(b.dataset.key);
  });

  // ---- Noti -----------------------------------------------------------

  // write lèt lesaren skriva paa lappen: i spalta, i rifta, eller attmed
  // rada i lista naar ordet er burte or boki.
  function write(id, fromNote) {
    const m = find(id);
    if (!m) return;
    hide();
    picked = fresh = id;
    writing = { id };
    draw();
    let s = column.slipOf(id) || drawn.has(id) && inRift(m);
    if (!s) {
      s = column.slip(m, "div");
      pill.replaceChildren(s);
      pill.classList.remove("menu");
      pill.classList.add("writing");
      show();
    }
    const t = writing.t = column.write(s, m.note, WORDS.note);
    t.focus({ preventScroll: true });
    // Eit trykk paa kanten av lappen er ikkje eit trykk utanfor.
    s.addEventListener("mousedown", (e) => {
      if (e.target !== t) e.preventDefault();
    });
    if (column.tied() !== id) column.tie(id, fromNote);
    t.addEventListener("blur", () => finish(true));
    t.addEventListener("keydown", (e) => {
      e.stopPropagation();
      if (e.isComposing || e.key !== "Escape" &&
        (e.key !== "Enter" || e.shiftKey)) return;
      e.preventDefault();
      finish(e.key === "Enter");
      if (window.Rift && Rift.eigar() === "note") Rift.lukk();
    });
  }

  // finish lagrar det ein skreiv, òg naar ein berre trykkjer attmed.
  function finish(save) {
    if (!writing) return;
    const { id, t } = writing, m = find(id);
    writing = null; // blur kjem att hit naar feltet vert teke burt
    hide();
    const note = t.value.trim().slice(0, LONGEST);
    // I rifta stend lappen; spalta legg sin eigen paa nytt.
    if (t.closest(".rift")) {
      const s = column.slip({ ...m, id, note }, "div");
      t.closest(".note-slip").replaceWith(s);
    }
    if (save && m && note !== m.note) {
      send(ledger.change([[m, { ...m, note }]]));
    } else {
      draw();
    }
  }

  // inRift legg lappen i rifta naar det ikkje er rom til spalta: yver
  // uppslaget um eit ord vart slege upp, elles aaleine.
  function inRift(m) {
    const s = column.slip(m, "div");
    const open = document.querySelector(".rift.open .riftinnhald");
    const old = open && open.querySelector(".note-slip");
    if (old && old.dataset.mark === m.id) {
      old.replaceWith(s);
      return s;
    }
    if (open && Rift.eigar() === "ord") {
      if (old) old.remove();
      open.prepend(s);
      light("");
      return s;
    }
    const b = (drawn.get(m.id) || [])[0];
    return b && window.Rift && Rift.opne({ range: b.range },
      (inn) => inn.append(s), { eigar: "note" }) ? s : null;
  }

  // inGap segjer um noti ligg aaleine i rifta.
  const inGap = (id) => window.Rift && Rift.eigar() === "note" &&
    !!document.querySelector('.rift.open .note-slip[data-mark="' +
      CSS.escape(id) + '"]');

  // ---- Trykk ----------------------------------------------------------

  // under fingeren: det stuttaste merket som er teikna der.
  function markAt(e) {
    const note = e.target.closest(".note-slip, .note-dot");
    if (note) return note.dataset.mark;
    if (!sheet || !sheet.contains(e.target) ||
      e.target.closest("a, button, .rift")) return "";
    const hits = marks().filter((m) => (drawn.get(m.id) || []).some((b) =>
      b.el.contains(e.target) &&
      Array.from(b.range.getClientRects()).some((r) =>
        e.clientX >= r.left - 2 && e.clientX <= r.right + 2 &&
        e.clientY >= r.top - 3 && e.clientY <= r.bottom + 5)));
    hits.sort((a, b) => a.text.length - b.text.length);
    return hits.length ? hits[0].id : "";
  }

  function pick(id) {
    const m = find(id);
    if (!m) return;
    held = null;
    picked = fresh = id;
    paint();
    buttons(m);
    show();
    if (m.note && !column.open()) inRift(m);
    column.tie(id);
  }

  // look syner noti til knappen i margen. Menyen høyrer til ordet.
  function look(id) {
    const m = find(id);
    if (!m) return;
    hide();
    picked = fresh = id;
    paint();
    inRift(m);
    column.tie(id, true);
  }

  // Kvar trykket var, lyt finnast fyrr bibliotek.js opnar rifta.
  let hit = "";
  document.addEventListener("click", (e) => {
    const word = waiting && sheet && sheet.contains(e.target) &&
      !e.target.closest("a, button, .rift, .note-slip, .fliser") &&
      window.wordAt && window.wordAt(e);
    if (word) {
      e.stopPropagation();
      e.preventDefault();
      reach(word);
      return;
    }
    hit = pill.contains(e.target) ? "" : markAt(e);
    // Trykket som let menyen att, gjer inkje anna, og ikkje heller
    // Ctrl-klikket som opna honom.
    if (!shut && !(menu && e.ctrlKey) || pill.contains(e.target)) return;
    e.stopPropagation();
    e.preventDefault();
  }, true);

  // ---- Høgreklikk -----------------------------------------------------
  // Menyen opnar seg naar knappen gjeng ned. StopTheMadness i Safari tek
  // «contextmenu» fraa sida og syner menyen til nettlesaren; daa stend
  // vaar yver ordet, og hin gjeng ned fraa musa. Med Shift fær ein berre
  // menyen til nettlesaren.

  // within segjer um musa er paa det som er valt.
  const within = (c, e) => Array.from(c.live.getClientRects()).some((r) =>
    e.clientX >= r.left - 2 && e.clientX <= r.right + 2 &&
    e.clientY >= r.top - 3 && e.clientY <= r.bottom + 3);

  function openMenu(e) {
    if (writing || e.shiftKey || e.target.closest(
      ".rift, .fliser, input, textarea, .hylletopp, a")) return false;
    const now = chosen(), sel = now && within(now, e) ? now : null;
    const id = sel ? "" : markAt(e);
    const word = !sel && !id && window.wordAt && window.wordAt(e);
    const c = sel || word && spot(word);
    if (!c && !id) return false;
    hide();
    near = { x: e.pageX, y: e.pageY };
    menu = true;
    held = c || null;
    picked = fresh = id;
    paint();
    buttons(id ? find(id) : marks().find((m) => sameSpot(m, c)));
    show();
    return true;
  }

  let press = null; // det siste trykket: slaget, og um menyen kom
  let shut = false; // trykket let menyen att
  document.addEventListener("pointerdown", (e) => {
    press = { touch: e.pointerType === "touch", opened: false };
    shut = menu && !pill.contains(e.target);
    if (shut) letGo();
    if (pill.contains(e.target) || press.touch) return;
    if (e.button === 2 || e.button === 0 && e.ctrlKey) {
      press.opened = openMenu(e);
    }
  });
  document.addEventListener("contextmenu", (e) => {
    if (press && press.touch) return; // systemet hev sin eigen
    if (pill.contains(e.target) || press && press.opened || openMenu(e)) {
      e.preventDefault();
    }
    press = null;
  });

  document.addEventListener("click", (e) => {
    if (!e.target.isConnected && !hit) return;
    const row = e.target.closest("[data-row]");
    if (row) { fromList(e, row); return; }
    const kind = e.target.closest("[data-only]");
    if (kind) { filter(+kind.dataset.only); return; }
    const tab = e.target.closest("[data-tab]");
    if (tab && tab.matches("button")) { turn(tab.dataset.tab); return; }
    const slip = e.target.closest(".note-slip");
    if (writing && slip && slip.contains(writing.t)) return;
    const onNote = !!slip || !!e.target.closest(".note-dot");
    if (!slip && e.target.closest(".rift, .fliser") ||
      !onNote && chosen()) return;
    if (!hit) {
      if (!pill.hidden || fresh || column.tied()) letGo();
      return;
    }
    finish(true);
    // Eit trykk til paa knappen i margen let rifta att.
    if (e.target.closest(".note-dot") && inGap(hit)) {
      letGo();
      Rift.lukk();
      return;
    }
    near = onNote ? null : { x: e.pageX, y: e.pageY };
    if (slip && !slip.closest(".rift")) reveal(hit);
    if (slip) write(hit, true);
    else if (onNote) look(hit);
    else pick(hit);
  });

  function seen() {
    const c = chosen();
    if (!c || writing || menu) return;
    hide();
    column.release();
    fresh = "";
    held = c;
    paint();
    buttons(marks().find((m) => sameSpot(m, c)));
    show();
  }
  document.addEventListener("pointerup", (e) => {
    // Menyen til nettlesaren vel ordet under seg; det er ikkje vaart.
    if (!e.button && !pill.contains(e.target)) setTimeout(seen, 0);
  });
  let still = 0;
  document.addEventListener("selectionchange", () => {
    if (!coarse.matches) return;
    clearTimeout(still); // handtaki er framleis i rørsla
    still = setTimeout(seen, 350);
  });

  // ---- Lista ----------------------------------------------------------
  // Ei onnor fana i innhaldslista under ryggen. Ho finst fyrst naar det
  // er noko i henne.

  const contents = () => document.querySelector(".spine .contents");

  // openList er lista naar ho er framme.
  function openList() {
    return document.querySelector(
      '.spine[open] .contents[data-tab="marks"]');
  }

  const blockNr = (id) => +(/\d+$/.exec(id) || [0])[0];

  function sorted(all = marks()) {
    const here = new Map(blocks().map((e, i) => [nameOf(e), i]));
    const at = (m) => here.has(m.block) ? here.get(m.block)
      : blockNr(m.block);
    return all.slice().sort((a, b) => a.part - b.part ||
      !!a.loose - !!b.loose || at(a) - at(b) || a.from - b.from);
  }

  function element(tag, cls, text) {
    const e = document.createElement(tag);
    e.className = cls;
    if (text) e.textContent = text;
    return e;
  }

  function rowOf(m) {
    if (!m.n) return bookmarkRow(m);
    const li = element("li", ""), a = element("a", "knapp stille");
    a.dataset.row = m.id;
    a.href = m.part === part ? "#" + m.block
      : parts[m.part] ? parts[m.part] + "#" + m.block : "#";
    if (m.loose) a.classList.add("loose");
    const words = element("span", "pencil-" + m.n, m.text);
    if (sheet && sheet.lang) words.lang = sheet.lang;
    const first = element("span", "quoted");
    first.append(words);
    if (m.card) first.append(element("i", "card-sign"));
    a.append(first);
    if (m.note) a.append(element("span", "row-note", m.note));
    li.append(a);
    return li;
  }

  function bookmarkRow(b) {
    const li = element("li", ""), a = element("a", "knapp stille beginning");
    a.dataset.row = b.id;
    a.href = b.part === part ? "#" + b.block
      : parts[b.part] ? parts[b.part] + "#" + b.block : "#";
    if (b.loose) a.classList.add("loose");
    const sign = element("i", "bookmark-sign");
    sign.setAttribute("role", "img");
    sign.setAttribute("aria-label", WORDS.bookmark);
    const words = element("span", "quoted", b.text);
    if (sheet && sheet.lang) words.lang = sheet.lang;
    a.append(sign, words);
    li.append(a);
    return li;
  }

  function list() {
    const c = contents();
    if (!c) return;
    const all = marks().concat(ledger.bookmarks().map(placeOf));
    let tabs = c.querySelector(".mark-tabs");
    let rows = c.querySelector(".mark-rows");
    if (!all.length) {
      if (tabs) { tabs.remove(); rows.remove(); }
      delete c.dataset.tab;
      return;
    }
    if (!tabs) {
      tabs = element("div", "mark-tabs");
      rows = element("ol", "mark-rows");
      c.prepend(tabs, rows);
    }
    const on = c.dataset.tab === "marks";
    const kinds = KINDS.filter((k) => marks().some((m) => m.n === k));
    if (!kinds.includes(only)) only = 0;
    const tab = (name, label, is) => '<button type="button" class="knapp"' +
      ' data-tab="' + name + '"' + (is ? ' aria-current="true"' : "") + ">" +
      label + "</button>";
    tabs.innerHTML = '<span class="byte">' +
      tab("contents", WORDS.contents, !on) + tab("marks", WORDS.marks, on) +
      "</span>" + (on && kinds.length > 1 ? '<span class="byte">' +
      kinds.map((k) => '<button type="button" class="knapp" data-only="' +
        k + '" aria-label="' + WORDS.mark + " " + k + '" aria-pressed="' +
        (only === k) + '">' + swatch(k) + hint(k) + "</button>").join("") +
      "</span>" : "");
    rows.replaceChildren(...sorted(all).filter((m) => !only || m.n === only)
      .map(rowOf));
  }

  function turn(name) {
    const c = contents();
    if (name === "marks") c.dataset.tab = name;
    else delete c.dataset.tab;
    list();
    c.scrollTop = 0;
    c.querySelector(".mark-tabs [aria-current]").focus();
  }

  function filter(k) {
    only = only === k ? 0 : k;
    list();
    return true;
  }

  // Eit merke i den same delen vert teke; i ein annan del ventar det til
  // sida er komi. Eit som er burte or boki, kann ein taka i lista.
  function fromList(e, row) {
    const m = find(row.dataset.row) || ledger.bookmarks()
      .find((b) => b.id === row.dataset.row);
    if (!m || e.metaKey || e.ctrlKey) return;
    if (m.loose) {
      e.preventDefault();
      pick(m.id);
    } else if (drawn.has(m.id) || stripOf(m.id)) {
      e.preventDefault();
      row.closest(".spine").open = false;
      goTo(m.id);
    } else {
      try { sessionStorage.setItem("mark", m.id); } catch (err) { /* */ }
    }
  }

  const stripOf = (id) => sheet && Array.from(
    sheet.querySelectorAll(".bookmark")).find((s) =>
    s.dataset.bookmark === id && s.style.visibility !== "hidden");

  function goTo(id) {
    const s = stripOf(id);
    if (s) {
      if (window.Rift) Rift.lukk(true);
      document.dispatchEvent(new Event("jump"));
      scrollBy(0, s.getBoundingClientRect().top - innerHeight / 4);
      return;
    }
    const b = (drawn.get(id) || [])[0];
    if (!b) return;
    if (window.Rift) Rift.lukk(true);
    const r = drawn.get(id)[0].range.getClientRects()[0];
    if (!r) return; // det andre maalet er framme
    document.dispatchEvent(new Event("jump"));
    scrollBy(0, r.top - innerHeight / 4);
    near = null;
    pick(id);
  }

  // ---- Fraa tenaren ---------------------------------------------------

  // load hentar merki, og legg paa det som ikkje er sendt enno. Kom det
  // ei endring medan svaret var paa veg, er det for gamalt. Det er det òg
  // naar utboksen vart send imedan: daa stend hendingi ingen stad, og me
  // spyr ein gong til.
  let lastText = ""; // det siste svaret, som tekst
  async function load(again) {
    const before = edits, waiting = Fraakopla.ventande().length;
    let got = null, text = "";
    try {
      const r = await fetch(base + "/marks/" + encodeURIComponent(BOOK));
      if (r.ok && !r.redirected) {
        text = await r.text();
        got = JSON.parse(text);
      }
    } catch (e) { /* utan nett: berre det som ligg i utboksen */ }
    if (before === edits && Fraakopla.ventande().length < waiting) {
      return load(again);
    }
    // Er det ikkje noko nytt, eller skriv lesaren, stend sida i ro.
    if (again && (!got || text === lastText || writing)) return;
    loaded = true;
    if (before !== edits) return;
    lastText = text;
    if (got) parts = got.parts;
    ledger.load(got, Fraakopla.ventande());
    if (picked && !find(picked)) hide();
    draw();
  }

  let soon = 0;
  function refresh() {
    clearTimeout(soon);
    soon = setTimeout(load, 1200);
  }

  function start() {
    column.clean();
    sheet = document.querySelector(".bolk, .stykkeark[data-del]");
    part = sheet ? +sheet.dataset.del : 0;
    draw();
  }

  // Knappen i ordboki laga eit kort (bibliotek.js). Det vert streka med
  // den blyanten lesaren nytta sist.
  document.addEventListener("card", (e) => {
    const c = e.detail.range && spot(e.detail.range);
    const m = c && make(c, lastKind());
    const events = ledger.carded(e.detail.card, m);
    if (events.length) fresh = m.id;
    send(events);
    refresh();
  });
  // Spaltone er sette eller tekne burt (saman.js).
  document.addEventListener("columns", () => {
    letGo();
    draw();
  });
  document.addEventListener("rift", () => {
    stack();
    paint();
    column.lay();
  });
  addEventListener("pageshow", (e) => { if (e.persisted) load(); });
  // Merki fraa telefonen kjem naar sida vert synleg att, og elles kvart
  // minutt.
  const poll = () => {
    if (document.visibilityState === "visible" && navigator.onLine) {
      load(true);
    }
  };
  document.addEventListener("visibilitychange", poll);
  setInterval(poll, 60000);
  let width = innerWidth, resized = 0;
  addEventListener("resize", () => {
    if (innerWidth === width) return; // berre tastaturet paa telefonen
    width = innerWidth;
    clearTimeout(resized);
    resized = setTimeout(draw, 150);
  });
  // lesar.js byter ſ og s i tekstnodane han fann, so dei lyt vera heile.
  document.addEventListener("letters", () => {
    letGo();
    clearSigns();
    setTimeout(draw, 0);
  });

  start();
  load().then(async () => {
    let id = "";
    try {
      id = sessionStorage.getItem("mark");
      sessionStorage.removeItem("mark");
    } catch (e) { /* inkje lager */ }
    await document.fonts.ready; // skrifti flytter teksten
    draw();
    if (id) goTo(id);
  });
})();
