// The reading list and the article page. Everything works without this
// file; here the list answers at once, and the article remembers where
// the reader was.
(function () {
  "use strict";

  // ---- Saving a link ------------------------------------------------
  // The row is there from the press, and its line fills while the
  // server fetches the article. Then the real list takes its place.
  function addRow(address) {
    var row = document.createElement("li"), host = address;
    try { host = new URL(address).host.replace(/^www\./, ""); }
    catch (e) { /* the server says what is wrong with it */ }
    row.className = "article-coming";
    row.innerHTML = '<span class="ball ring"></span>' +
      '<span class="article-title"></span><p class="article-line"></p>';
    row.querySelector(".article-title").textContent = host;
    var rows = document.querySelector(".article-rows");
    rows.insertBefore(row, rows.firstChild);
    return row;
  }

  function takeList(html) {
    var page = new DOMParser().parseFromString(html, "text/html");
    var list = page.querySelector(".article-list");
    if (!list) throw new Error("no list");
    document.querySelector(".article-list").replaceWith(list);
  }

  document.addEventListener("submit", function (e) {
    var form = e.target;
    if (!form.matches(".article-add")) return;
    e.preventDefault();
    var field = form.elements.url, button = form.querySelector("button");
    var failed = document.querySelector(".article-failed");
    if (failed) failed.remove();
    var row = addRow(field.value.trim());
    var body = new URLSearchParams(new FormData(form));
    button.disabled = true;
    fetch(form.action, { method: "POST", body: body })
      .then(function (r) { return r.text(); })
      .then(takeList)
      .catch(function () { row.remove(); button.disabled = false; });
  });

  // ---- The reading place --------------------------------------------
  // The first block still on the screen, by its id (SPEC.md §6). A
  // block never changes, so the place holds on any screen.
  var article = document.querySelector(".article");
  if (!article) return;
  var blocks = Array.prototype.slice.call(
    article.querySelectorAll('[id^="a1.b"]'));
  var address = location.pathname, sent = article.dataset.place, timer = 0;

  function topLine() {
    return document.querySelector(".hylletopp")
      .getBoundingClientRect().bottom;
  }

  // While the split is open its copy of the text has moved: wait.
  function place() {
    if (document.querySelector(".rift")) return null;
    if (scrollY < 40) return "";
    var top = topLine() + 4;
    for (var i = 0; i < blocks.length; i++) {
      if (blocks[i].getBoundingClientRect().bottom > top) {
        return blocks[i].id;
      }
    }
    return null;
  }

  function send() {
    clearTimeout(timer);
    var now = place();
    if (now === null || now === sent) return;
    sent = now;
    fetch(address, { method: "POST", keepalive: true,
      body: new URLSearchParams({ block: now, offset: 0 }) })
      .catch(function () {});
  }

  var start = sent && document.getElementById(sent);
  if (start && !location.hash) {
    scrollTo(0, start.getBoundingClientRect().top + scrollY -
      topLine() - 12);
  }
  addEventListener("scroll", function () {
    clearTimeout(timer);
    timer = setTimeout(send, 700);
  }, { passive: true });
  addEventListener("pagehide", send);
})();
