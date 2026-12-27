// Side by side: a book and its translation (pairs.go). The page itself is
// one edition, as always; this is what the button in the bar does.
//
// On a wide screen it sets two columns. Each pair is one row, and in a
// pair of several paragraphs each step is a row in the grid: the short
// paragraphs stand level with the sentences that say the same. On a phone
// the button turns the page to the other language at the same place, and
// a word looked up can show its paragraph in the other language.
//
// The blocks of the page stay the ones they were, with their ids, so
// marks, cards and the reading place go on as before. The blocks of the
// other edition have their id in data-other: a mark can't be made there,
// for it would belong to another book.
window.Saman = (function () {
  "use strict";

  const button = document.querySelector(".pair-button");
  const sheet = document.querySelector(".stykkeark[data-del]");
  if (!button || !sheet) return null;
  const base = document.querySelector('meta[name="grunn"]').content;
  const { own, other, book, name, url } = button.dataset;
  const narrow = matchMedia("(max-width: 599px)");
  let on = button.dataset.columns === "true"; // the reader wants columns
  let shown = false;                     // they are there now
  let before = [];                       // paragraphs that were cut
  let order = [];                        // the page as it was

  // ---- What the other edition has -------------------------------------
  let got = null, asked = null;
  function take(template) {
    if (!template) return null;
    got = { rows: JSON.parse(template.dataset.rows), block: new Map() };
    template.content.querySelectorAll("[id]").forEach((e) => {
      if (/^a\d+\.b\d+$/.test(e.id)) got.block.set(e.id, foreign(e));
    });
    return got;
  }

  // foreign makes a block of the other edition ready to stand here.
  function foreign(e) {
    e.querySelectorAll(".notemerke, .sidetal").forEach((x) => x.remove());
    [e, ...e.querySelectorAll("[id], [data-b]")].forEach((x) => {
      x.dataset.other = x.dataset.b || x.id;
      delete x.dataset.b;
      x.removeAttribute("id");
    });
    [e, ...e.querySelectorAll("img")].forEach((x) => {
      const src = x.getAttribute("src");
      if (src && src.startsWith("img/")) {
        x.src = base + "/bok/" + encodeURIComponent(book) + "/" + src;
      }
    });
    return e;
  }

  function fetched() {
    if (got) return Promise.resolve(got);
    asked = asked || fetch(url).then((r) => {
      if (!r.ok || r.redirected) throw new Error(r.status);
      return r.text();
    }).then((html) => take(new DOMParser()
      .parseFromString(html, "text/html").querySelector("template.besides")));
    asked.catch(() => { asked = null; });
    return asked;
  }

  // ---- Cutting --------------------------------------------------------
  // cut puts each piece of p in a span of its own. at is where the pieces
  // start, counted as in SPEC.md.
  function cut(p, at) {
    const places = at.map((n) => place(p, n));
    const end = document.createRange();
    end.selectNodeContents(p);
    const pieces = [];
    // From the back, so the places before are still good.
    for (let i = places.length - 1; i >= 0; i--) {
      const r = document.createRange();
      r.setStart(...places[i]);
      r.setEnd(p, p.childNodes.length);
      const s = document.createElement("span");
      s.className = "piece";
      s.append(r.extractContents());
      pieces.unshift(s);
    }
    p.replaceChildren(...pieces);
    p.classList.add("cut");
    return pieces;
  }

  // place is the node and offset where n units of text are before.
  function place(p, n) {
    if (!n) return [p, 0];
    const walk = document.createTreeWalker(p, NodeFilter.SHOW_TEXT |
      NodeFilter.SHOW_ELEMENT);
    let node;
    while ((node = walk.nextNode())) {
      if (node.nodeType === 1) {
        if (node.matches("br")) n--;
      } else if (n < node.length) {
        return [node, n];
      } else {
        n -= node.length;
      }
    }
    return [p, p.childNodes.length];
  }

  // cells gives the blocks of one side of a row, a list for each step. A
  // step holds whole blocks or one piece of a block (internal/pair).
  function cells(blocks, starts) {
    const all = starts.map(() => []);
    blocks.forEach((b, i) => {
      if (!b) return;
      const at = [], step = [];
      starts.forEach(([block, from], k) => {
        if (block === i && from > 0) { at.push(from); step.push(k); }
      });
      // The step the block begins in: the last to start at or before it.
      let first = 0;
      starts.forEach(([block, from], k) => {
        if (block < i || block === i && !from) first = k;
      });
      if (!at.length) { all[first].push(b); return; }
      cut(b, [0, ...at]).forEach((s, k) =>
        all[k ? step[k - 1] : first].push(s));
    });
    return all;
  }

  const startsOf = (row, side) => [[0, 0], ...(row.steps || [])
    .map((s) => s.slice(side, side + 2))];

  // ---- The columns ----------------------------------------------------
  function column(blocks, starts, lang, page) {
    const all = []; // in the order of the text, as marks need it
    cells(blocks, starts).forEach((cell, k) => {
      if (!cell.length) return;
      let box = cell[0];
      if (box.matches(".piece")) {
        // Of a block in pieces, the pieces are the items in the grid.
        if (!all.includes(box.parentNode)) all.push(box.parentNode);
      } else {
        box = document.createElement("div");
        box.className = "side";
        box.append(...cell);
        all.push(box);
      }
      box.style.gridArea = k + 1 + " / " + (page ? 2 : 1);
    });
    all.forEach((e) => {
      if (!page) return;
      e.classList.add("other");
      e.lang = e.lang || lang;
      e.dataset.book = book;
      e.dataset.page = page;
    });
    return all;
  }

  function build() {
    let last = null;
    order = Array.from(sheet.childNodes);
    got.rows.forEach((row) => {
      const mine = (row.a || []).map((id) => {
        const e = document.getElementById(id);
        return e && e.parentElement === sheet ? e : null;
      });
      const theirs = (row.b || []).map((id) => {
        const e = got.block.get(id);
        return e && e.cloneNode(true);
      });
      const first = mine.find(Boolean);
      if (row.a && !first) return;
      const pair = document.createElement("div");
      pair.className = "prosepar";
      if (first) first.before(pair);
      else if (last) last.after(pair);
      else sheet.prepend(pair);
      const mineAt = startsOf(row, 0);
      before.push(...mineAt.filter(([, from]) => from)
        .map(([i]) => mine[i]).filter((e, i, l) => e && l.indexOf(e) === i)
        .map((e) => [e, Array.from(e.cloneNode(true).childNodes)]));
      pair.append(...column(mine, mineAt, "", 0),
        ...column(theirs, startsOf(row, 2), other, row.page || 1));
      last = pair;
    });
    sheet.classList.add("saman");
    shown = true;
  }

  function unbuild() {
    before.forEach(([e, nodes]) => {
      e.replaceChildren(...nodes);
      e.classList.remove("cut");
    });
    before = [];
    sheet.append(...order);
    sheet.querySelectorAll(".prosepar").forEach((pair) => pair.remove());
    order = [];
    sheet.classList.remove("saman");
    shown = false;
  }

  // ---- The place on the page ------------------------------------------
  function under() {
    const bar = document.querySelector(".bokstong");
    return bar ? Math.max(0, bar.getBoundingClientRect().bottom) : 0;
  }

  // box is where a block is, also one in pieces, which has no box itself.
  function box(e) {
    if (!e.matches(".cut")) return e.getBoundingClientRect();
    const r = document.createRange();
    r.selectNodeContents(e);
    return r.getBoundingClientRect();
  }

  const blocksIn = (root) => Array.from(root.querySelectorAll("[id]"))
    .filter((e) => /^a\d+\.b\d+$/.test(e.id) && !e.closest(".riftkopi"));

  // at is the first block of the page in pair with a line under y. When
  // the page has none there, it is the last one before.
  function at(pair, y) {
    for (let p = pair; p; p = p.previousElementSibling) {
      const all = p.matches(".prosepar") ? blocksIn(p) : p.id ? [p] : [];
      const e = p === pair && all.find((b) => box(b).bottom > y) ||
        all[all.length - 1];
      if (e) return e;
    }
    return blocksIn(sheet)[0] || pair;
  }

  // line is the first whole line under the bar: its block, how far into
  // the text it starts, and where it stands.
  function line() {
    const y = under() + 8;
    const r = document.createRange();
    for (const e of blocksIn(sheet)) {
      if (box(e).bottom <= y) continue;
      const walk = document.createTreeWalker(e, NodeFilter.SHOW_TEXT);
      let node, n = 0;
      while ((node = walk.nextNode())) {
        for (const w of node.data.matchAll(/\S+/g)) {
          r.setStart(node, w.index);
          r.setEnd(node, w.index + w[0].length);
          const top = r.getBoundingClientRect().top;
          if (top >= y) return { e, n: n + w.index, top };
        }
        n += node.length;
      }
      // A picture has no lines. Of a paragraph only half a line was left.
      if (!n) return { e, n: 0, top: box(e).top };
    }
    return null;
  }

  // back puts the same words where they were.
  function back(l) {
    if (!l) return;
    let n = l.n, node, top = box(l.e).top;
    const walk = document.createTreeWalker(l.e, NodeFilter.SHOW_TEXT);
    while ((node = walk.nextNode())) {
      if (n < node.length) {
        const r = document.createRange();
        r.setStart(node, n);
        r.setEnd(node, n + 1);
        top = r.getBoundingClientRect().top;
        break;
      }
      n -= node.length;
    }
    document.dispatchEvent(new Event("jump"));
    scrollBy({ top: top - l.top, behavior: "instant" });
  }

  // ---- The button -----------------------------------------------------
  function face() {
    button.classList.toggle("one", on);
    button.querySelector(".wide").textContent = on ? own : "Saman";
  }

  function set(want) {
    if (want === shown) return;
    if (window.Rift) Rift.lukk(true);
    const l = line();
    if (want) build(); else unbuild();
    back(l);
    document.dispatchEvent(new Event("columns"));
  }

  // turn goes to the same place in the other edition.
  function turn() {
    const l = line(), id = l && l.e.id;
    let to = null;
    for (const row of got.rows) {
      const i = (row.a || []).indexOf(id);
      if (row.b) {
        to = { page: row.page, id: row.b[0] };
        (i < 0 ? [] : row.steps || []).forEach((s) => {
          if (s[0] < i || s[0] === i && s[1] <= l.n) {
            // A step inside a block: the block is as near as we get.
            to.id = row.b[s[2]];
          }
        });
      }
      if (i >= 0 && to) break;
    }
    if (to) {
      location.href = base + "/bok/" + encodeURIComponent(book) + "/" +
        to.page + "#" + to.id;
    }
  }

  button.addEventListener("click", () => {
    if (narrow.matches) {
      fetched().then(turn).catch(() => {});
      return;
    }
    fetched().then(() => {
      on = !on;
      face();
      set(on);
      fetch(button.dataset.save, { method: "POST", redirect: "manual",
        body: new URLSearchParams({ vising: on ? "saman" : "fyrste" }) })
        .catch(() => {});
    }).catch(() => {});
  });

  // A tablet that is turned has room for the columns, or no longer has.
  narrow.addEventListener("change", () => {
    if (!on) return;
    fetched().then(() => set(on && !narrow.matches)).catch(() => {});
  });

  take(document.querySelector("template.besides"));
  if (on && got && !narrow.matches) build();

  // ---- One paragraph in the other language ----------------------------
  // peek gives the text that goes with a block, or null.
  function peek(id) {
    return fetched().then(() => {
      const row = got.rows.find((r) => (r.a || []).includes(id));
      if (!row || !row.b) return null;
      const i = row.a.indexOf(id), a = startsOf(row, 0);
      const theirs = cells(row.b.map((b) => {
        const e = got.block.get(b);
        return e && e.cloneNode(true);
      }), startsOf(row, 2));
      const box = document.createElement("div");
      box.className = "peek";
      box.lang = other;
      theirs.forEach((cell, k) => {
        const next = a[k + 1];
        const starts = a[k][0] <= i;
        const ends = !next || next[0] > i || next[0] === i && next[1] > 0;
        if (!starts || !ends) return;
        cell.forEach((e) => {
          if (!e.matches(".piece")) { box.append(e); return; }
          // Pieces of one paragraph that follow each other are one.
          const p = document.createElement("p");
          p.append(...e.childNodes);
          const was = box.lastElementChild;
          if (was && was.matches(".joined")) was.append(...p.childNodes);
          else { p.className = "joined"; box.append(p); }
        });
      });
      return box;
    });
  }

  return { at, box, peek, name, narrow: () => narrow.matches };
})();
