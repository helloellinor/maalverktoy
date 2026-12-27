// «Lesen»: marks a book as read, and takes the mark away again. The
// button on the shelf stays down while one goes through the books; the one
// on the title page and after the last page is for that book alone.
//
// Each press is an event in the outbox (offline.js), so it can be made
// without a net. What is not sent yet, a page from the server or from the
// cache does not know of, so it is put on top.
(function () {
  "use strict";

  const stamp = document.getElementById("stamp");

  const ids = (s) => (s || "").split(" ").filter(Boolean)
    .map(decodeURIComponent);
  const list = (a) => a.map(encodeURIComponent).join(" ");

  // show sets the mark on one book, everywhere on the page.
  function show(book, on) {
    document.querySelectorAll("[data-editions]").forEach((a) => {
      if (!ids(a.dataset.editions).includes(book)) return;
      const marked = ids(a.dataset.marked).filter((id) => id !== book);
      if (on) marked.push(book);
      a.dataset.marked = list(marked);
      a.classList.toggle("is-read", marked.length > 0);
    });
    document.querySelectorAll("[data-read-book]").forEach((k) => {
      if (k.dataset.readBook === book) k.setAttribute("aria-pressed", on);
    });
  }

  function mark(book, on) {
    show(book, on);
    Fraakopla.hending({ type: on ? "read.set" : "read.clear", book });
  }

  // waiting puts on what the server has not got yet, the oldest first.
  function waiting() {
    Fraakopla.ventande().forEach((e) => {
      if (e.type === "read.set") show(e.book, true);
      if (e.type === "read.clear") show(e.book, false);
    });
  }

  function stamping(on) {
    stamp.setAttribute("aria-pressed", on);
    document.body.classList.toggle("stamping", on);
  }
  const isStamping = () => stamp && stamp.ariaPressed === "true";

  document.addEventListener("click", (e) => {
    const k = e.target.closest("[data-read-book]");
    if (k) mark(k.dataset.readBook, k.getAttribute("aria-pressed") !== "true");
    if (e.target.closest("#stamp")) stamping(!isStamping());
  });

  // While the button is down, a book is marked and not opened. A work is
  // read when one edition is; unmarking it goes for them all.
  document.addEventListener("click", (e) => {
    const a = isStamping() && e.target.closest("[data-editions]");
    if (!a || e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    e.stopPropagation();
    const marked = ids(a.dataset.marked);
    if (marked.length) marked.forEach((id) => mark(id, false));
    else mark(a.dataset.book, true);
  }, true);
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && isStamping()) stamping(false);
  });

  waiting();
  if (stamp) {
    stamp.hidden = false;
    // hylla.js puts in new shelves when one sorts and searches.
    new MutationObserver(waiting).observe(document.querySelector(".bib"),
      { childList: true, subtree: true });
  }
})();
