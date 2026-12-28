// The background part holds the key and asks heim. Only the word and its
// language are sent, never where they were read.
//
// Safari does not read this file as UTF-8, so it is ASCII only.
"use strict";

const LIBRARY = "https://bibliotek.tail3b07b9.ts.net";
// The languages heim looks up without a book (SPEC.md, Lookups);
// TestSafariKnowsTheLanguages holds the list to heim's own.
const KNOWN = ["nn", "nb", "da", "sv", "en", "de", "fr", "nl"];

// ask sends the word to heim, and gives the answer or what is wrong.
async function ask(path, word, lang, more) {
  if (!KNOWN.includes(lang)) {
    return { problem: "Heim tek ikkje dette m\u00E5let enno." };
  }
  const { token } = await browser.storage.local.get("token");
  if (!token) return { problem: "Nykelen vantar: sj\u00E5 innstillingane." };
  const r = await fetch(LIBRARY + "/api/v1/" + path, {
    method: "POST", credentials: "omit", referrerPolicy: "no-referrer",
    cache: "no-store",
    headers: { "Authorization": "Bearer " + token,
      "Content-Type": "application/json" },
    body: JSON.stringify({ book: "", lang, form: word, ...more }),
  });
  if (r.status === 401) return { problem: "Heim kjenner ikkje nykelen." };
  if (!r.ok) return { problem: "Heim svara " + r.status + "." };
  return { answer: r, late: r.headers.has("X-Late") };
}

// lookup is the line of data, for the plain card.
async function lookup(m) {
  const a = await ask("lookup", String(m.word), String(m.lang));
  return a.answer ? { line: await a.answer.json(), late: a.late } : a;
}

// page is a piece of the reader's own card, as HTML.
async function page(m) {
  const more = m.piece === "ord" ? { shown: Number(m.shown) || 0 }
    : { quotes: !!m.quotes };
  const a = await ask(m.piece === "ord" ? "ord" : "soga",
    String(m.word), String(m.lang), more);
  return a.answer ? { html: await a.answer.text() } : a;
}

browser.runtime.onMessage.addListener((m, sender, answer) => {
  const give = { lookup, page }[m.what];
  if (give) {
    give(m).then(answer, () => answer({ problem: "Heim svarar ikkje." }));
    return true;
  }
  // From the page in the gap to the script round it, in the same tab.
  if (sender.tab && ["card", "height", "shut"].includes(m.what)) {
    browser.tabs.sendMessage(sender.tab.id, m, { frameId: 0 })
      .then(answer, () => answer(null));
    return true;
  }
});
