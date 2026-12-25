// The text of excerpts, as SPEC.md has it. Run by TestQuotes; alone:
// node testdata/quotes_test.mjs
import assert from "node:assert/strict";
import { createRequire } from "node:module";
const Q = createRequire(import.meta.url)("../statisk/quotes.js");

const sea = { text: "Havet lyer.", source: "Ingvild Straumnes, Fyret, s. 9",
  url: "", note: "Til Kari & co" };
const glue = { text: "Lim tørkar.", source: "Lim", note: "",
  url: "https://example.org/lim?a=1&b=2" };
const PAGE = "https://bibliotek.example/excerpt/abc";

assert.equal(Q.text([sea], false, ""),
  "«Havet lyer.»\nIngvild Straumnes, Fyret, s. 9");
assert.equal(Q.text([sea], true, PAGE), "«Havet lyer.»\n" +
  "Ingvild Straumnes, Fyret, s. 9\nMerknad: Til Kari & co\n" + PAGE);
assert.equal(Q.text([sea, glue], true, PAGE), "«Havet lyer.»\n" +
  "Ingvild Straumnes, Fyret, s. 9\nMerknad: Til Kari & co\n\n" +
  "«Lim tørkar.»\nLim\nhttps://example.org/lim?a=1&b=2\n\n" + PAGE);
assert.equal(Q.text([{ text: "Berre ord" }], true, ""), "«Berre ord»");

assert.equal(Q.quoted("«Kom!»"), "«Kom!»");
assert.equal(Q.quoted("«Kom!» sa ho. «No!»"), "««Kom!» sa ho. «No!»»");

assert.equal(Q.link([sea], ""), "");
assert.equal(Q.link([sea], PAGE), PAGE);
assert.equal(Q.link([glue, glue], ""), glue.url);
assert.equal(Q.link([glue], PAGE), "", "two links: none is the one");
assert.equal(Q.link([{ text: "a", url: "javascript:1" }], ""), "");

const to = Q.svar([{ text: "1 + 1\n= 2 & så", source: "Å" }], false, PAGE);
assert.ok(to.startsWith("eg.svar:/share?text=%C2%AB1%20%2B%201%0A%3D%202%20" +
  "%26%20s%C3%A5%C2%BB%0A%C3%85%0Ahttps%3A%2F%2F"), to);
const back = new URL(to).searchParams;
assert.equal(back.get("url"), PAGE);
assert.equal(back.get("text"), "«1 + 1\n= 2 & så»\nÅ\n" + PAGE);
assert.ok(!Q.svar([sea], false, "").includes("url="));
assert.doesNotThrow(() => Q.svar([{ text: "a\uD83D" }], false, ""));

const measure = (s) => Array.from(s).length;
assert.deepEqual(Q.wrap("ein to tre fire", 7, measure),
  ["ein to", "tre", "fire"]);
assert.deepEqual(Q.wrap("a\n\nb", 7, measure), ["a", "", "b"]);
assert.deepEqual(Q.wrap("no Grunnlovsdagen", 6, measure),
  ["no", "Grunnl", "ovsdag", "en"]);
assert.deepEqual(Q.wrap("🌊🌊🌊", 2, measure), ["🌊🌊", "🌊"]);
assert.deepEqual(Q.wrap("ab", 0, measure), ["a", "b"], "it ends");
assert.equal(Q.words([sea, glue]), 22);
