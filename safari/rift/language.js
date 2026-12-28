// The language of a page that does not say it: GjetMaal in
// internal/epub/maal.go, with the same marks. Each language has words that
// are common in it and rare in the others, and the one with the most of
// them in the text has it. TestSafariLanguages holds the two together.
(function () {
  "use strict";

  var MARKS = {
    nn: "ikkje eg berre noko kva korleis heile mykje dei ho",
    nb: "ikke jeg bare noe hva hvordan hele mye de hun",
    da: "ikke jeg af noget hvad hvordan meget blev efter også de hun",
    sv: "och inte jag att är som från också efter hon det",
    en: "the and of is with that",
    de: "und der nicht ist das die",
    fr: "les des est et une dans pas sont qui du",
    nl: "het een van niet ik zijn en dat maar ook" // so it is not taken
  };                                               // for another
  var ENOUGH = 5;    // marks round the word; with fewer, look wider
  var MOST = 20000;  // characters
  var EDGE = /^[.,;:!?«»“”"'()–—]+|[.,;:!?«»“”"'()–—]+$/g;
  var SILENT = "script, style, noscript, template, textarea, code, pre";

  // guess gives the language and how many of its marks there are.
  function guess(text, among) {
    var count = new Map(), best = { lang: "", marks: 0 };
    text.toLowerCase().split(/\s+/).forEach(function (w) {
      w = w.replace(EDGE, "");
      if (w) count.set(w, (count.get(w) || 0) + 1);
    });
    (among || Object.keys(MARKS)).forEach(function (lang) {
      var n = 0;
      MARKS[lang].split(" ").forEach(function (w) {
        n += count.get(w) || 0;
      });
      if (n > best.marks) best = { lang: lang, marks: n };
    });
    return best;
  }

  function textOf(el) {
    var walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    var text = "", t;
    while (text.length < MOST && (t = walk.nextNode())) {
      if (!t.parentElement.closest(SILENT)) text += t.data + " ";
    }
    return text;
  }

  // near looks at the text round the node, and wider until it is sure: a
  // page may have more than one language.
  function near(node, among) {
    var found = { lang: "", marks: 0 };
    for (var el = node.parentElement; el; el = el.parentElement) {
      found = guess(textOf(el), among);
      if (found.marks >= ENOUGH || el === document.body) break;
    }
    return found.lang;
  }

  var it = { MARKS: MARKS, guess: guess, near: near };
  if (typeof module === "object") module.exports = it; // the test
  else window.RiftLanguage = it;
})();
