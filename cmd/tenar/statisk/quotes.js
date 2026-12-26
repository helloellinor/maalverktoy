// The shapes an excerpt is sent in (SPEC.md, Excerpts), without the page:
// allmarks.js uses them, and testdata/quotes_test.mjs tries them in node.
// A quote is { text, source, url, note }.
const Quotes = (() => {
  "use strict";
  const MOST_WORDS = 3000; // UTF-16 units of the books' words at once
  const MOST_TEXT = 4000;  // of the whole text, into Svar

  // Words that are one whole quotation keep the marks they have.
  const quoted = (s) => s.startsWith("«") &&
    s.indexOf("»") === s.length - 1 ? s : "«" + s + "»";

  // text is the plain text. page is the address of the page made for
  // these quotes, or "".
  function text(quotes, notes, page) {
    const each = quotes.map((q) => [quoted(q.text), q.source, q.url,
      notes && q.note && "Merknad: " + q.note].filter(Boolean).join("\n"));
    if (!page) return each.join("\n\n");
    return each.length === 1 ? each[0] + "\n" + page
      : each.concat(page).join("\n\n");
  }

  const words = (quotes) => quotes.reduce((n, q) => n + q.text.length, 0);

  // link is the one address in the text, or "".
  function link(quotes, page) {
    const all = new Set(quotes.map((q) => q.url).concat(page)
      .filter((u) => /^https?:\/\//.test(u || "")));
    return all.size === 1 ? [...all][0] : "";
  }

  // svar is the address that opens Svar on the Mac.
  function svar(quotes, notes, page) {
    const url = link(quotes, page);
    // A half of a surrogate pair would make encodeURIComponent throw.
    const enc = (s) => encodeURIComponent(s.replace(
      /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/g,
      "\uFFFD"));
    return "eg.svar:/share?text=" + enc(text(quotes, notes, page)) +
      (url && "&url=" + enc(url));
  }

  // wrap breaks a text into lines no wider than wide. A word that is
  // wider alone is broken where it must be.
  function wrap(s, wide, measure) {
    const lines = [];
    for (const part of s.split("\n")) {
      let line = "";
      for (let word of part.split(/[ \t]+/).filter(Boolean)) {
        if (line && measure(line + " " + word) <= wide) {
          line += " " + word;
          continue;
        }
        if (line) lines.push(line);
        while (measure(word) > wide) {
          const c = Array.from(word);
          let n = c.length - 1;
          while (n > 1 && measure(c.slice(0, n).join("")) > wide) n--;
          if (n < 1) break;
          lines.push(c.slice(0, n).join(""));
          word = c.slice(n).join("");
        }
        line = word;
      }
      lines.push(line);
    }
    return lines;
  }

  return { MOST_WORDS, MOST_TEXT, quoted, text, words, link, svar, wrap };
})();
if (typeof module === "object") module.exports = Quotes;
