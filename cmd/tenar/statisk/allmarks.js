// The page with the marks in all the books: filter by line, book and
// words, pick some, and send them (SPEC.md, Excerpts). The page is whole
// without this; every row is a link to its place.
(() => {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const base = document.querySelector('meta[name="grunn"]').content;
  const rows = Array.from(document.querySelectorAll(".mark"));
  const field = $("leit").elements.q, books = $("books"), kinds = $("kinds");
  const send = $("send"), withNotes = $("notes"), sheet = $("sheet");
  const KEEP = "allmarks";
  const touch = matchMedia("(pointer: coarse)").matches;

  let line = 0, book = "", kind = "", picking = false;
  const picks = new Set();
  let made = null; // the page made last: { key, id, address }

  const textOf = (row, sel) => {
    const e = row.querySelector(sel);
    return e ? e.textContent : "";
  };
  const quoteOf = (row) => ({ id: row.dataset.id,
    text: textOf(row, ".words"), source: row.dataset.source,
    author: row.dataset.author, title: row.dataset.title,
    number: row.dataset.number, url: row.dataset.url,
    note: textOf(row, ".row-note, .note-text") });

  // ---- Filter ---------------------------------------------------------

  const plain = (s) => s.toLowerCase().normalize("NFC").replace(/\s+/g, " ");
  const hay = new Map(rows.map((r) => {
    const q = quoteOf(r);
    return [r, plain([q.text, q.note, q.title, q.author].join("\n"))];
  }));

  function filter() {
    const words = plain(field.value).split(" ").filter(Boolean);
    let any = false;
    rows.forEach((r) => {
      const on = (!line || r.dataset.n === String(line)) &&
        !(picking && r.dataset.n === "0") && // a bookmark is not sent
        (!book || r.dataset.book === book) &&
        (!kind || r.closest(".group").dataset.kind === kind) &&
        words.every((w) => hay.get(r).includes(w));
      (r.closest("li") || r).hidden = !on;
      any = any || on;
    });
    document.querySelectorAll(".group").forEach((g) => {
      g.hidden = !Array.from(g.querySelectorAll(".mark"))
        .some((r) => !(r.closest("li") || r).hidden);
    });
    if (rows.length) $("none").hidden = any;
    document.querySelectorAll("#pencils button").forEach((b) =>
      b.setAttribute("aria-pressed", String(+b.value === line)));
    const current = (list, is) => list && list.querySelectorAll("a")
      .forEach((a) => {
        if (is(a.dataset)) a.setAttribute("aria-current", "true");
        else a.removeAttribute("aria-current");
      });
    current(books, (d) => d.book === book);
    current(kinds, (d) => d.kind === kind);
  }

  field.addEventListener("input", filter);
  $("leit").addEventListener("submit", (e) => {
    e.preventDefault();
    field.blur(); // the keyboard goes away
  });
  $("pencils").addEventListener("click", (e) => {
    const b = e.target.closest("button");
    if (!b) return;
    line = line === +b.value ? 0 : +b.value;
    filter();
  });
  [books, kinds].forEach((list) => list &&
    list.addEventListener("click", (e) => {
      const a = e.target.closest("a");
      if (!a) return;
      e.preventDefault();
      if (list === books) book = a.dataset.book;
      else kind = a.dataset.kind;
      filter();
      scrollTo(0, 0);
    }));

  // ---- What the reader does with a mark in its list ---------------------
  // A row that is done with stays, dim and with «Angre», until the page is
  // left. The log gets the mark as it was, with another kind or done.

  function count(row, n) {
    if (!kinds) return;
    ["", row.closest(".group").dataset.kind].forEach((k) => {
      const t = kinds.querySelector('[data-kind="' + k + '"] .tal');
      t.textContent = +t.textContent + n;
    });
  }

  // settle shows the row as done with, or as it was.
  function settle(button, off) {
    const row = button.closest("li");
    if (row.classList.contains("settled") === off) return;
    row.classList.toggle("settled", off);
    button.dataset.name = button.dataset.name || button.textContent;
    button.textContent = off ? "Angre" : button.dataset.name;
    count(row, off ? -1 : 1);
  }

  // change is the event the button writes, or the one that undoes it.
  function change(button, off) {
    const to = button.dataset.to;
    return { ...JSON.parse(button.dataset.set), ...("done" in button.dataset
      ? { kind: to, done: off } : { kind: off ? to : "none" }) };
  }

  document.addEventListener("click", (e) => {
    const b = e.target.closest(".act");
    if (!b) return;
    if (!b.dataset.set) { // «Del»: pick this one, and show the ways
      picking = true;
      picks.clear();
      picks.add(b.closest("li").querySelector(".mark").dataset.id);
      noNotes();
      filter();
      show();
      send.scrollIntoView({ block: "nearest" });
      return;
    }
    const off = !b.closest("li").classList.contains("settled");
    Fraakopla.hending(change(b, off)).catch(() => {});
    settle(b, off);
  });

  // What is not sent yet is not in the page from the server.
  function unsent() {
    const buttons = new Map(Array.from(document.querySelectorAll(
      ".act[data-set]"), (b) => [JSON.parse(b.dataset.set).mark, b]));
    Fraakopla.ventande().forEach((e) => {
      const b = e.type === "mark.set" && buttons.get(e.mark);
      if (!b) return;
      settle(b, "done" in b.dataset ? !!e.done
        : !!e.kind && e.kind !== "none");
    });
  }

  // ---- Picking --------------------------------------------------------

  // chosen are the picked marks, as they stand in the list. One that is
  // filtered away is still picked.
  const chosen = () => rows.filter((r) => picks.has(r.dataset.id))
    .map(quoteOf);
  const noted = () => !withNotes.hidden &&
    withNotes.getAttribute("aria-pressed") === "true";
  const keyOf = (quotes) => JSON.stringify([quotes.map((q) => q.id),
    noted()]);
  const pageFor = (quotes) => made && made.key === keyOf(quotes)
    ? made.address : "";

  function say(words) {
    $("word").textContent = words;
    $("word").hidden = !words;
    room();
  }
  function room() {
    document.body.style.setProperty("--send", send.offsetHeight + "px");
  }

  function show() {
    document.body.classList.toggle("picking", picking);
    $("pick").setAttribute("aria-pressed", String(picking));
    rows.forEach((r) => {
      const on = picking && picks.has(r.dataset.id);
      r.classList.toggle("picked", on);
      const inner = r.querySelector("a");
      if (picking) {
        r.setAttribute("role", "checkbox");
        r.setAttribute("aria-checked", String(on));
        r.tabIndex = 0;
        if (inner) inner.tabIndex = -1;
      } else {
        ["role", "aria-checked", "tabindex"].forEach((a) =>
          r.removeAttribute(a));
        if (inner) inner.removeAttribute("tabindex");
      }
    });
    const quotes = chosen(), n = quotes.length;
    send.hidden = !picking;
    $("count").textContent = n + " sitat";
    withNotes.hidden = !quotes.some((q) => q.note);
    const long = Quotes.words(quotes) > Quotes.MOST_WORDS;
    send.querySelectorAll("[data-way]").forEach((b) => {
      b.disabled = !n || long;
    });
    say(long ? "For langt å dele. Vel færre merke." : "");
  }

  // forget the choice of notes: it is made anew for each sending.
  const noNotes = () => withNotes.setAttribute("aria-pressed", "false");

  $("pick").addEventListener("click", () => {
    picking = !picking;
    picks.clear();
    noNotes();
    filter();
    show();
  });
  withNotes.addEventListener("click", () => {
    withNotes.setAttribute("aria-pressed", String(!noted()));
    say("");
  });
  function toggle(row) {
    const id = row.dataset.id;
    if (!picks.delete(id)) picks.add(id);
    noNotes();
    show();
  }
  document.addEventListener("click", (e) => {
    const row = e.target.closest(".mark");
    if (!row) return;
    if (picking) {
      e.preventDefault();
      toggle(row);
    } else if (e.target.closest("a[href]")) {
      // highlights.js goes on to the mark when the book is open
      try { sessionStorage.setItem("mark", row.dataset.id); }
      catch (err) { /* no store: the block is in the address */ }
    }
  });
  document.addEventListener("keydown", (e) => {
    const row = picking && e.target.closest && e.target.closest(".mark");
    if (row && (e.key === " " || e.key === "Enter")) {
      e.preventDefault();
      toggle(row);
    } else if (picking && e.key === "Escape" && !sheet.open) {
      $("pick").click();
    }
  });

  // ---- Sending --------------------------------------------------------

  async function copy(text, tell) {
    try {
      await navigator.clipboard.writeText(text);
      tell("Kopiert");
    } catch (e) {
      tell("Vart ikkje kopiert");
    }
  }

  function button(name, press) {
    const b = document.createElement("button");
    b.className = "knapp";
    b.type = "button";
    b.textContent = name;
    b.addEventListener("click", press);
    return b;
  }

  // open shows what was made, with its buttons; tell writes under them.
  function open(thing, name, buttons) {
    const row = document.createElement("div"), p = document.createElement("p");
    row.className = "row";
    p.setAttribute("role", "status");
    const tell = (s) => { p.textContent = s; };
    row.append(...buttons(tell), button("Lat att", () => sheet.close()));
    sheet.setAttribute("aria-label", name);
    sheet.replaceChildren(thing, row, p);
    sheet.showModal();
  }
  sheet.addEventListener("click", (e) => {
    if (e.target !== sheet) return; // the backdrop, or the edge
    const r = sheet.getBoundingClientRect();
    if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top ||
        e.clientY > r.bottom) sheet.close();
  });

  const shared = (data) => navigator.share(data).catch(() => { /* let go */ });

  const ways = {
    copy(quotes) {
      copy(Quotes.text(quotes, noted(), pageFor(quotes)), say);
    },

    async picture(quotes) {
      const blob = await draw(quotes, noted());
      if (!blob) {
        say("For langt til eitt bilete. Vel færre merke.");
        return;
      }
      const img = new Image(), url = URL.createObjectURL(blob);
      img.src = url;
      img.alt = Quotes.text(quotes, noted(), "");
      sheet.addEventListener("close", () => URL.revokeObjectURL(url),
        { once: true });
      const file = new File([blob], "sitat.png", { type: "image/png" });
      open(img, "Bilete", (tell) => {
        const all = [];
        if (navigator.canShare && navigator.canShare({ files: [file] })) {
          all.push(button("Del", () => shared({ files: [file] })));
        }
        if (window.ClipboardItem) {
          all.push(button("Kopier", () => navigator.clipboard.write(
            [new ClipboardItem({ "image/png": blob })]).then(
            () => tell("Kopiert"), () => tell("Vart ikkje kopiert"))));
        }
        const save = document.createElement("a");
        save.className = "knapp";
        save.href = url;
        save.download = file.name;
        save.textContent = "Lagra";
        return all.concat(save);
      });
    },

    async link(quotes) {
      let address = pageFor(quotes);
      if (!address) {
        const key = keyOf(quotes);
        const r = await fetch(base + "/api/v1/excerpts", { method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ marks: quotes.map((q) => q.id),
            notes: noted() }) });
        const answer = await r.json().catch(() => ({}));
        if (!r.ok) {
          say(answer.message || "Vart ikkje laga");
          return;
        }
        address = location.origin + base + answer.path;
        made = { key, id: answer.id, address };
        listPages();
      }
      const input = document.createElement("input");
      input.readOnly = true;
      input.value = address;
      input.setAttribute("aria-label", "Lenkje");
      input.addEventListener("focus", () => input.select());
      const { id } = made;
      open(input, "Lenkje", (tell) => {
        const look = document.createElement("a");
        look.className = "knapp";
        look.href = address;
        look.target = "_blank";
        look.rel = "noreferrer";
        look.textContent = "Opna";
        const all = [button("Kopier", () => copy(address, tell)), look,
          button("Ta attende", async () => {
            if (await takeBack(id)) sheet.close();
            else tell("Vart ikkje teken attende");
          })];
        if (touch && navigator.share) {
          all.unshift(button("Del", () => shared({ url: address })));
        }
        return all;
      });
    },

    svar(quotes) {
      const page = pageFor(quotes);
      const text = Quotes.text(quotes, noted(), page);
      if (text.length > Quotes.MOST_TEXT) {
        say("For langt til Svar. Vel færre merke.");
        return;
      }
      if (touch && navigator.share) {
        shared({ text });
        return;
      }
      // No browser tells whether an app opened.
      location.href = Quotes.svar(quotes, noted(), page);
      say("Opna ikkje Svar seg? Trykk Kopier og lim inn der.");
    },
  };

  send.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-way]");
    if (!b) return;
    const quotes = chosen();
    say("");
    b.disabled = true;
    try {
      await ways[b.dataset.way](quotes);
    } catch (err) {
      say("Fekk ikkje kontakt");
    }
    b.disabled = false;
  });
  sheet.addEventListener("close", () => sheet.replaceChildren());

  // ---- The pages that are out -----------------------------------------

  async function takeBack(id) {
    const r = await fetch(base + "/api/v1/excerpts/" + id,
      { method: "DELETE" }).catch(() => null);
    if (!r || !r.ok && r.status !== 404) return false;
    if (made && made.id === id) made = null;
    listPages();
    return true;
  }

  // The owner sees everyone's, and so who made each.
  const everyone = "owner" in $("pages").dataset;

  async function listPages() {
    let all;
    try {
      const r = await fetch(base + "/api/v1/excerpts", { cache: "no-store" });
      if (!r.ok || r.redirected) return;
      all = await r.json();
    } catch (e) { return; }
    $("pages").hidden = !all.length;
    $("pages").querySelector("ul").replaceChildren(...all.map((p) => {
      const li = document.createElement("li");
      const first = document.createElement("span");
      const by = document.createElement("b");
      by.textContent = p.by || "Du";
      const time = document.createElement("time"), day = new Date(p.made);
      first.textContent = p.first;
      time.dateTime = p.made;
      time.textContent = day.getDate() + "." + (day.getMonth() + 1) + "." +
        day.getFullYear();
      const b = button("Ta attende", async () => {
        b.disabled = true;
        if (!await takeBack(p.id)) b.disabled = false;
      });
      b.setAttribute("aria-label", "Ta attende: " + p.first);
      li.append(first, ...(everyone ? [by] : []), time, b);
      return li;
    }));
  }

  // ---- The picture ----------------------------------------------------

  // draw sets the words on a sheet of light paper, as high as they need.
  async function draw(quotes, notes) {
    const WIDE = 1080, EDGE = 96, HIGHEST = 12000;
    const INK = "#1F1913", SOFT = "#5B5043", PAPER = "#FBF6EB";
    const kinds = { words: ["400 58px Garamond, Georgia, serif", 76, INK],
      source: ["400 38px Garamond, Georgia, serif", 50, SOFT],
      note: ["italic 400 42px Garamond, Georgia, serif", 56, INK] };
    const parts = [];
    quotes.forEach((q, i) => {
      parts.push([Quotes.quoted(q.text), "words", i ? 84 : 0]);
      if (q.source) parts.push([q.source, "source", 28]);
      if (notes && q.note) parts.push([q.note, "note", 28]);
    });
    await Promise.all(parts.map(([s, kind]) =>
      document.fonts.load(kinds[kind][0], s).catch(() => [])));

    const canvas = document.createElement("canvas");
    const c = canvas.getContext("2d");
    const lines = [];
    let y = EDGE;
    for (const [s, kind, above] of parts) {
      const [font, high] = kinds[kind];
      c.font = font;
      y += above;
      for (const l of Quotes.wrap(s, WIDE - 2 * EDGE,
        (t) => c.measureText(t).width)) {
        lines.push([l, kind, y + high * 0.74]);
        y += high;
      }
    }
    if (y + EDGE > HIGHEST) return null;
    canvas.width = WIDE;
    canvas.height = Math.ceil(y + EDGE);
    c.fillStyle = PAPER;
    c.fillRect(0, 0, canvas.width, canvas.height);
    for (const [l, kind, at] of lines) {
      [c.font, , c.fillStyle] = kinds[kind];
      c.fillText(l, EDGE, at);
    }
    return new Promise((done) => canvas.toBlob(done, "image/png"));
  }

  // ---- From one view to the other, and back from a book ---------------

  const keep = (turn) => {
    try {
      sessionStorage.setItem(KEEP, JSON.stringify({ turn, q: field.value,
        line, book, kind, picking, picks: [...picks] }));
    } catch (e) { /* no store: the page starts afresh */ }
  };
  $("views").addEventListener("click", () => keep(true));
  addEventListener("pagehide", () => {
    let old = null;
    try { old = JSON.parse(sessionStorage.getItem(KEEP)); } catch (e) { /* */ }
    if (!old || !old.turn) keep(false);
  });
  addEventListener("resize", room);

  let old = null;
  try {
    old = JSON.parse(sessionStorage.getItem(KEEP));
    sessionStorage.removeItem(KEEP);
  } catch (e) { /* no store */ }
  const nav = performance.getEntriesByType("navigation")[0];
  if (old && (old.turn || nav && nav.type === "back_forward")) {
    field.value = old.q;
    // A choice the page does not show, must not hide anything.
    line = $("pencils").offsetParent ? old.line : 0;
    book = books ? old.book : "";
    kind = kinds && kinds.querySelector('[data-kind="' + old.kind + '"]')
      ? old.kind : "";
    picking = old.picking;
    const here = new Set(rows.map((r) => r.dataset.id));
    old.picks.filter((id) => here.has(id)).forEach((id) => picks.add(id));
  } else {
    field.value = "";
  }
  unsent();
  filter();
  show();
  listPages();
})();
