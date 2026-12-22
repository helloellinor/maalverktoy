// The reading list. The form works without this file; here the list
// answers at once.
(function () {
  "use strict";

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
})();
