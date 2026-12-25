// One page of the mock: view.html?view=list|notebook|cards|pick. The
// markup is that of malar/topp.html, hylla.html and highlights.js.
const view = new URLSearchParams(location.search).get("view") || "list";
const picking = view === "pick";
const picked = picking ? [1, 3] : [];
const book = (m) => BOOKS.find((b) => b.id === m.book);
const place = (m) => [m.part, m.at].filter(Boolean).join(", ");
const each = (list, f) => list.map(f).join("");

const head = `
<nav class="hylletopp apparat">
  <span class="vinstre"><a class="knapp home" href="#"><span class="mini"
    aria-hidden="true"><i class="f2"></i><i class="f0"></i><i
    class="f5"></i></span><span class="word">Bibliotek</span></a></span>
  <h1 class="her"><span class="namn aaleine">Merke</span></h1>
  <span class="hogre"><a class="kortlenkje knapp" href="#">Kort
    <span class="forfalne">4</span></a></span>
</nav>`;
const search = `<form id="leit" role="search"><input type="search"
  placeholder="Leit i merke" aria-label="Leit"></form>`;
const pencils = `<div class="byte pencils" role="group"
  aria-label="Strek">${each([1, 2, 3, 4], (n) => `<button class="knapp"
  aria-label="Merke ${n}" aria-pressed="false"><span
  class="pencil-${n} stroke">&emsp;&emsp;</span></button>`)}</div>`;
const words = (m) => `<span class="quoted" lang="${book(m).lang}"><span
  class="pencil-${m.n}">${m.text}</span>${m.card
    ? '<i class="card-sign"></i>' : ""}</span>`;
const slip = (m) => m.note
  ? `<span class="note-slip"><span class="note-text">${m.note}</span></span>`
  : "";
const tick = (m) => picking ? `<span class="tick${picked.includes(m.id)
  ? " on" : ""}"></span>` : "";

const send = `<div class="send papir apparat"><span
  class="count">2 utdrag</span><button class="knapp">Kopier</button><button
  class="knapp">Bilete</button><button class="knapp">Lenkje</button><button
  class="knapp">Send</button></div>`;

function list() {
  return `${head}
<main class="bib apparat"><div class="library">
  <div class="index-rail rail">${search}${pencils}
    <div class="index-sheet papir"><ul class="index-list">
      <li><a href="#" aria-current="true"><span>Alle bøker</span><span
        class="tal">${MARKS.length}</span></a></li>
      ${each(BOOKS, (b) => `<li><a href="#"><span>${b.title}</span><span
        class="tal">${MARKS.filter((m) => m.book === b.id).length}</span>
        </a></li>`)}
    </ul></div>${picking ? send : ""}</div>
  <div class="papir sheet">${each(BOOKS, (b) => `
    <section><h2 class="group">${b.title} <small>${b.by}</small></h2>
    <ol class="mark-rows">${each(MARKS.filter((m) => m.book === b.id),
      (m) => `<li><a class="knapp stille${picked.includes(m.id)
        ? " picked" : ""}" href="#">${tick(m)}<span class="body">
        ${words(m)}${m.note ? `<span class="row-note">${m.note}</span>`
        : ""}</span><span class="spot">${place(m) || "Artikkel"}
        </span></a></li>`)}</ol></section>`)}
  </div></div></main>`;
}

function notebook() {
  const days = [...new Set(MARKS.map((m) => m.day))];
  return `${head}
<div class="volume bound f6"><main class="ark-flate papir">
  <div class="tools-row">${search}${pencils}</div>
  ${each(days, (d) => `<h2 class="group day">${d}</h2>
  ${each(MARKS.filter((m) => m.day === d), (m) => `<div class="entry">
    <div class="said">${words(m)}<a class="from i-tekst"
      href="#">${[book(m).title, m.at].filter(Boolean).join(", ")}</a></div>
    <div class="mine">${slip(m)}</div></div>`)}`)}
</main></div>`;
}

function cards() {
  return `${head}
<main class="bib apparat"><div class="tools-row">${search}${pencils}</div>
${each(BOOKS, (b) => `<section class="tray"><h2 class="tab ${b.f}">
  ${b.title}</h2><div class="spread">${each(
    MARKS.filter((m) => m.book === b.id), (m) => `<article
    class="papir slipcard">${words(m)}<span class="spot">${
    place(m) || b.by}</span>${slip(m)}</article>`)}</div></section>`)}
</main>`;
}

const draw = { notebook, cards }[view] || list;
document.body.className = view === "notebook" ? "stykke-sida notebook"
  : "hylle-sida " + view;
document.body.innerHTML = draw();
