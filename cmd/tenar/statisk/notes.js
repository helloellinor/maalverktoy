// Notane: lappar i ei spalta til vinstre for boki, og ei remsa av
// papir millom lina og lappen. highlights.js veit kva merke som hev
// notar, og kvar i teksten dei stend; her er berre papiret.
//
// Spalta finst berre naar det er rom til henne. Elles ligg lappen i
// rifta under lina, og ein knapp i margen syner at han finst.
//
// wordAt(id) er rektangelet kring den fyrste lina av merket, med edge, der
// blokki byrjar til vinstre, eller null.
// light(id) lyser upp ordet medan musa er paa lappen.
// nameOf(kind) er namnet paa slaget, eller "" for eit merke fraa fyrr.
// Lappen og snori hev farge og form etter slaget.
function noteColumn(wordAt, light, nameOf) {
  "use strict";
  const WIDE = 250;    // px spalta er, kor breidt vindauget so er
  const EDGE = 20;     // px millom boki og vindauget paa hi sida
  const TITLE = 60;    // teikn av teksten som stend øvst paa lappen
  const UNDER = 14;    // px av remsa som ligg under lappen
  const UNDERLINE = 48; // px av ordet remsa kann ganga under
  const SVG = "http://www.w3.org/2000/svg";
  const root = document.documentElement;
  const still = matchMedia("(prefers-reduced-motion: reduce)");

  const rail = document.createElement("div");
  rail.className = "notes apparat";
  const panel = document.createElement("div");
  panel.className = "note-panel";
  rail.append(panel);

  let sheet = null, book = null;
  let strip = null, tied = "", around = "";
  const slips = () => Array.from(panel.children);
  const slipOf = (id) => slips().find((s) => s.dataset.mark === id);
  // inGap er lappen naar han ligg i rifta, under lina til ordet.
  const inGap = (id) => Array.from(document.querySelectorAll(
    ".rift.open .note-slip")).find((s) => s.dataset.mark === id);
  const anySlip = (id) => slipOf(id) || inGap(id);

  // ---- Lappen -------------------------------------------------------

  function shorten(text) {
    const t = text.replace(/\s+/g, " ");
    if (t.length <= TITLE) return t;
    return t.slice(0, t.lastIndexOf(" ", TITLE) + 1 || TITLE).trimEnd() +
      "…";
  }

  // slip er ein lapp. I spalta er han ein knapp med ordet øvst; i rifta
  // ligg han rett under ordet, og daa trengst det ikkje.
  function slip(m, tag, words, lang) {
    const s = document.createElement(tag);
    s.className = "note-slip";
    s.dataset.mark = m.id;
    if (tag === "button") s.type = "button";
    if (words) {
      const b = document.createElement("b");
      b.textContent = shorten(words);
      b.lang = lang;
      s.append(b);
    }
    const t = document.createElement("span");
    t.className = "note-text";
    t.textContent = m.note;
    s.append(t);
    dress(s, m);
    return s;
  }

  // dress gjev lappen slaget: fargen, streken under ordet og namnet.
  function dress(s, m) {
    const name = nameOf(m.kind);
    if (name) s.dataset.kind = m.kind;
    else delete s.dataset.kind;
    const b = s.querySelector("b");
    if (b) b.className = name ? "pencil-" + m.n : "";
    let k = s.querySelector(".slip-kind");
    if (!name) {
      if (k) k.remove();
      return;
    }
    if (!k) {
      k = document.createElement("span");
      k.className = "slip-kind";
      s.append(k);
    }
    if (k.textContent !== name) k.textContent = name;
  }

  // write byter teksten paa lappen med eit felt.
  function write(s, note, label) {
    const t = document.createElement("textarea");
    t.rows = 1;
    t.setAttribute("aria-label", label);
    t.value = note;
    const grow = () => {
      t.style.height = "auto";
      t.style.height = t.scrollHeight + "px";
    };
    t.addEventListener("input", grow);
    s.querySelector(".note-text").replaceWith(t);
    grow();
    return t;
  }

  // ---- Spalta -------------------------------------------------------

  // room er kvar boki lyt standa, so det er rom til spalta; 0 um det
  // ikkje gjeng. Boki vert aldri smalare av notane.
  function room(s) {
    const b = s.closest(".volume") || s, host = b.parentElement;
    const css = getComputedStyle(host);
    const free = host.clientWidth - parseFloat(css.paddingLeft) -
      parseFloat(css.paddingRight) - b.offsetWidth;
    return free < WIDE + EDGE ? 0
      : Math.max(WIDE, Math.floor(free / 2));
  }

  // settle flytter boki til høgre for spalta, eller attende.
  function settle(at, glide) {
    const from = book.getBoundingClientRect().left;
    root.classList.toggle("with-notes", at > 0);
    if (at) {
      root.style.setProperty("--notes-at", at + "px");
      root.style.setProperty("--notes-wide", WIDE + "px");
    }
    if (!glide || still.matches) return;
    const d = from - book.getBoundingClientRect().left;
    if (d) {
      book.animate([{ transform: "translateX(" + d + "px)" },
        { transform: "none" }],
      { duration: 260, easing: "cubic-bezier(0.32, 0, 0.24, 1)" });
    }
  }

  // show legg lappane i spalta. list er merki i den rekkja dei stend i
  // teksten; writing er den lappen ein skriv paa, og han fær vera.
  // expect held romet ope til notane er komne.
  function show(s, list, writing, expect, glide) {
    if (sheet !== s) release(true);
    sheet = s;
    book = s && (s.closest(".volume") || s);
    const at = s && (list.length || expect) ? room(s) : 0;
    if (s) settle(at, glide);
    else root.classList.remove("with-notes");
    if (!at) {
      if (tied && !inGap(tied)) release(true);
      panel.replaceChildren();
      rail.remove();
      return;
    }
    if (rail.nextSibling !== s) s.before(rail);
    const old = new Map(slips().map((e) => [e.dataset.mark, e]));
    list.forEach(({ m, lang }, i) => {
      let e = old.get(m.id);
      old.delete(m.id);
      const same = e && (writing === m.id || e.matches("button") &&
        e.querySelector(".note-text").textContent === m.note &&
        e.firstChild.textContent === shorten(m.text));
      if (same) dress(e, m);
      if (!same) {
        const fresh = slip(m, writing === m.id ? "div" : "button", m.text,
          lang);
        fresh.classList.toggle("tied", tied === m.id);
        if (e) e.replaceWith(fresh);
        e = fresh;
      }
      if (panel.children[i] !== e) {
        panel.insertBefore(e, panel.children[i] || null);
      }
    });
    old.forEach((e) => e.remove());
    if (tied && !anySlip(tied)) release();
    follow();
  }

  // seen er den delen av spalta som er i vindauget.
  function seen() {
    const r = panel.getBoundingClientRect();
    return { top: Math.max(0, r.top), bottom: Math.min(innerHeight, r.bottom) };
  }

  // bring rullar spalta so lappen syner.
  function bring(s) {
    const r = s.getBoundingClientRect(), v = seen();
    const d = r.top < v.top + 8 ? r.top - v.top - 8
      : r.bottom > v.bottom - 8
        ? Math.min(r.bottom - v.bottom + 8, r.top - v.top - 8) : 0;
    if (d) {
      panel.scrollBy({ top: d, behavior: still.matches ? "auto" : "smooth" });
    }
  }

  // follow lèt lappane til ord utanfor vindauget stiga attende, og held
  // deim som høyrer til det ein ser, framme i spalta.
  function follow() {
    if (!rail.isConnected) return;
    const near = slips().filter((s) => {
      const r = wordAt(s.dataset.mark);
      const on = !!r && r.bottom > 0 && r.top < innerHeight;
      s.classList.toggle("off", !on);
      return on;
    });
    const now = near.map((s) => s.dataset.mark).join();
    if (now === around) return;
    around = now;
    if (near.length && !tied && !panel.matches(":hover, :focus-within")) {
      bring(near[0]);
    }
  }

  // ---- Remsa --------------------------------------------------------

  // path er remsa fraa under lappen, ned eller upp i margen, og ein tunn
  // traad millom linone fram under ordet, so det ikkje ser ut som heile
  // lina er streka. Ligg lappen i rifta, gjeng remsa beint upp til ordet.
  // Alt er rekna fraa hyrna av arket. Svaret er dei fire punkti i kurva,
  // og traaden.
  function path() {
    const s = anySlip(tied), w = wordAt(tied);
    if (!s || !w) return null;
    const o = sheet.getBoundingClientRect(), r = s.getBoundingClientRect();
    if (!slipOf(tied)) return [upTo(w, r, o), ""];
    const v = seen();
    const x = r.right - o.left - UNDER;
    const y = Math.max(v.top + 4, Math.min(v.bottom - 4, r.top + 27)) - o.top;
    const line = w.bottom - o.top - 1;
    const end = w.edge - o.left - 6;
    const word = Math.min(w.right, w.left + UNDERLINE) - o.left;
    return [[[x, y], [x + 58, y], [Math.min(-8, x + 30), line], [end, line]],
      "M" + n(end) + " " + n(line) + "H" + n(word)];
  }

  const n = (k) => Math.round(k * 10) / 10;

  // cords er snorene i remsa: ei bylgja for ein stavefeil, tvo jamsides
  // for det som er uklaart, og elles kurva sjølv. Perlone er stilt i
  // highlights.css.
  const STEPS = 160, WAVE = 3.2, PACE = 3.4, TAPER = 20, APART = 3.6;
  function cords(p, kind) {
    const offset = { typo: [(t, all) => WAVE * Math.sin(t / PACE) *
      Math.min(1, (all - t) / TAPER)],
    unclear: [() => -APART, () => APART] }[kind];
    if (!offset) {
      return ["M" + p[0].map(n).join(" ") + "C" +
        p.slice(1).flat().map(n).join(" ")];
    }
    const points = [];
    let length = 0;
    for (let i = 0; i <= STEPS; i++) {
      const t = i / STEPS, u = 1 - t;
      const at = (k) => u * u * u * p[0][k] + 3 * u * u * t * p[1][k] +
        3 * u * t * t * p[2][k] + t * t * t * p[3][k];
      const x = at(0), y = at(1), was = points[i - 1];
      const dx = was ? x - was.x : 0, dy = was ? y - was.y : 0;
      const step = Math.hypot(dx, dy);
      length += step;
      points.push({ x, y, length, nx: step ? -dy / step : 0,
        ny: step ? dx / step : 0 });
    }
    points[0].nx = points[1].nx;
    points[0].ny = points[1].ny;
    return offset.map((f) => "M" + points.map((q) => {
      const d = f(q.length, length);
      return n(q.x + q.nx * d) + " " + n(q.y + q.ny * d);
    }).join("L"));
  }
  function upTo(w, r, o) {
    const to = (w.left + Math.min(w.right, w.left + 2 * UNDERLINE)) / 2;
    const from = Math.max(r.left + 18, Math.min(r.right - 18, to));
    const y = r.top - o.top, end = w.bottom - o.top - 1;
    const mid = (y + end) / 2, a = from - o.left, z = to - o.left;
    return [[a, y], [a, mid], [z, mid], [z, end]];
  }

  function lay() {
    if (!strip) return;
    if (!anySlip(tied)) { release(true); return; } // rifta er att
    const w = wordAt(tied);
    if (w && (w.bottom < -innerHeight || w.top > 2 * innerHeight)) {
      release(); // lesaren er faren vidare
      return;
    }
    const d = path();
    if (!d) return;
    const kind = anySlip(tied).dataset.kind || "";
    const all = [d[1], ...cords(d[0], kind).flatMap((c) => [c, c])];
    if (strip.dataset.kind !== kind || strip.children.length !== all.length) {
      strip.dataset.kind = kind;
      strip.replaceChildren(...all.map((_, i) => {
        const p = document.createElementNS(SVG, "path");
        p.setAttribute("class", !i ? "thread" : i % 2 ? "rim" : "body");
        // Perlone er mælte i px, og kjem fram som dei er.
        if (!i || kind !== "vocabulary") p.setAttribute("pathLength", 1);
        return p;
      }));
    }
    all.forEach((s, i) => strip.children[i].setAttribute("d", s));
  }

  // tie legg remsa fraa den enden ein trykte paa.
  function tie(id, fromNote) {
    const s = anySlip(id);
    if (!s) { release(); return; }
    if (tied === id && !fromNote) return;
    release(tied === id);
    tied = id;
    s.classList.add("tied");
    strip = document.createElementNS(SVG, "svg");
    strip.setAttribute("class", "note-strip" + (slipOf(id) ? "" : " up"));
    strip.setAttribute("aria-hidden", "true");
    strip.style.setProperty("--from", fromNote ? 1 : -1);
    sheet.append(strip);
    lay();
    strip.getBoundingClientRect(); // so rørsla byrjar i den rette enden
    strip.classList.add("there");
    light("");
    if (slipOf(id)) bring(s);
  }

  // release dreg remsa attende same vegen.
  function release(now) {
    const s = tied && anySlip(tied), gone = strip;
    tied = "";
    strip = null;
    if (s) s.classList.remove("tied");
    if (!gone) return;
    light("");
    gone.classList.remove("there");
    if (now || still.matches) gone.remove();
    else setTimeout(() => gone.remove(), 560);
  }

  // clean tek burt papir som kom med sida fraa historia.
  function clean() {
    release(true);
    document.querySelectorAll(".note-strip, .notes").forEach((e) => {
      if (e !== rail) e.remove();
    });
  }

  let due = 0;
  function moved() {
    lay();
    if (!due) {
      due = requestAnimationFrame(() => { due = 0; follow(); });
    }
  }
  addEventListener("scroll", moved, { passive: true });
  panel.addEventListener("scroll", lay, { passive: true });
  if (window.ResizeObserver) {
    const o = new ResizeObserver(lay); // rifta og feltet ein skriv i
    o.observe(document.body);
    o.observe(panel);
  }
  panel.addEventListener("pointerover", (e) => {
    const s = e.target.closest(".note-slip");
    if (e.pointerType !== "touch") light(s ? s.dataset.mark : "");
  });
  panel.addEventListener("pointerleave", () => light(""));

  return { show, tie, release, slip, dress, write, clean, slipOf, lay,
    tied: () => tied, open: () => rail.isConnected };
}
