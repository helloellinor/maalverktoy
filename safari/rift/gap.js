// The page in the gap: the reader's own card (card.js). It asks for its
// word by the number in its address, and says how high it is, so the gap
// can follow.
(function () {
  "use strict";

  var id = location.hash.slice(1), into = document.getElementById("card");
  var said = 0;

  // The library's sheets go by data-theme, as the reader sets it.
  var dark = matchMedia("(prefers-color-scheme: dark)");
  function dress() {
    document.documentElement.dataset.theme = dark.matches ? "dark" : "light";
  }
  dress();
  dark.addEventListener("change", dress);

  function tell(what, more) {
    return browser.runtime.sendMessage(
      Object.assign({ what: what, id: id }, more));
  }
  function height() {
    var h = into.offsetHeight;
    if (h && h !== said) tell("height", { height: said = h });
  }

  // choices are what the reader has chosen on the card. They are kept in
  // the extension: what a page in a frame keeps by itself is one store for
  // each site.
  function store(choices) {
    return {
      get: function (name) { return choices[name] || null; },
      set: function (name, value) {
        choices[name] = value;
        browser.storage.local.set({ choices: choices });
      }
    };
  }

  // page is a piece of the card, as the library draws it.
  function page(q, piece, more) {
    return browser.runtime.sendMessage(Object.assign({ what: "page",
      piece: piece, word: q.word, lang: q.lang }, more))
      .then(function (a) {
        if (a && a.html !== undefined) return a.html;
        throw Object.assign(new Error("no answer"),
          { words: a && a.problem });
      });
  }

  new ResizeObserver(height).observe(into);
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape") tell("shut");
  });
  Promise.all([tell("card"), browser.storage.local.get("choices")])
    .then(function (a) {
      var q = a[0];
      if (!q) return;
      into.innerHTML = RiftCard.start(q.word);
      RiftCard.open(into, {
        store: store(a[1].choices || {}),
        word: function (shown) {
          return page(q, "ord", { shown: shown });
        },
        story: function (quotes) {
          return page(q, "soga", { quotes: quotes });
        }
      });
    });
})();
