// The card, drawn as plain as it can be: the word, its language and the
// answer as it came. The real card from the reader takes its place later.
// Used in the extension's own page (gap.js), and by the content script
// where a site does not let that page in.
(function () {
  "use strict";

  var NAMES = { nn: "nynorsk", nb: "bokmål", da: "dansk", sv: "svensk",
    en: "engelsk", de: "tysk", fr: "fransk", nl: "nederlandsk" };
  var STYLE = `
.card {
  box-sizing: border-box; padding: 12px 22px 16px; border-radius: 3px;
  border-top: 2px solid #B4452F; background: #FBF3DC; color: #2A2017;
  font: 400 17px/1.45 Garamond, ui-serif, Georgia, serif;
  overflow-wrap: anywhere;
}
.word { font-size: 30px; font-weight: 700; line-height: 1.1; }
.lang { margin-left: 10px; font-style: italic; }
.text { margin: 8px 0 0; white-space: pre-wrap; }
@media (prefers-color-scheme: dark) {
  .card { background: #3A3123; color: #EADFCB; }
}
`;

  function piece(tag, kind, text) {
    var e = document.createElement(tag);
    e.className = kind;
    e.textContent = text;
    return e;
  }

  // draw puts the card in root, a document or a shadow root.
  function draw(root, into, q, text) {
    if (!root.adoptedStyleSheets.length || !root.cardStyle) {
      var sheet = new CSSStyleSheet();
      sheet.replaceSync(STYLE);
      root.adoptedStyleSheets = root.adoptedStyleSheets.concat(sheet);
      root.cardStyle = true;
    }
    var card = piece("div", "card", "");
    card.append(piece("span", "word", q.word),
      piece("span", "lang", NAMES[q.lang] || q.lang || "?"),
      piece("p", "text", text));
    into.replaceChildren(card);
  }

  // meaning is every meaning in the answer, as text.
  function meaning(line) {
    var out = [];
    (line.entries || []).forEach(function (e) {
      out.push([e.lemma, e.class, e.dictionary || e.src]
        .filter(Boolean).join(" · "));
      (e.senses || e.lines || []).forEach(function (s) {
        out.push("  " + s);
      });
    });
    (line.chain || []).forEach(function (c) {
      out.push([c.lang, c.word, c.sense].filter(Boolean).join(" · "));
    });
    return out.join("\n") || "–";
  }

  // fill looks the word up and draws, and asks again while a dictionary
  // is still on its way. on() is called when the card has a new size;
  // still() says whether anybody is looking.
  function fill(root, into, q, on, still) {
    function show(text) { draw(root, into, q, text); on(); }
    show("…");
    (function ask(left) {
      browser.runtime.sendMessage({ what: "lookup", word: q.word,
        lang: q.lang }).then(function (a) {
        if (!still()) return;
        if (!a || !a.line) { show(a && a.problem || "–"); return; }
        show(meaning(a.line));
        if (a.late && left > 0) {
          setTimeout(function () { if (still()) ask(left - 1); }, 1500);
        }
      }, function () { if (still()) show("–"); });
    })(5);
  }

  window.RiftCard = { fill: fill };
})();
