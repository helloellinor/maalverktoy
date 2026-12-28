// The background part holds the key and asks heim. Only the word and its
// language are sent, never where they were read.
"use strict";

const LIBRARY = "https://bibliotek.tail3b07b9.ts.net";
// The languages heim knows without a book. Any other is read as Danish
// there, and the wrong answer is kept (uppslag.go, bokslag).
const SHEETS = { nn: "nn", nb: "nb", da: "", nl: "nl" };

async function lookup(word, lang) {
  if (!(lang in SHEETS)) {
    return { problem: "Heim tek ikkje dette målet enno." };
  }
  const { token } = await browser.storage.local.get("token");
  if (!token) return { problem: "Nykelen vantar: sjå innstillingane." };
  const r = await fetch(LIBRARY + "/api/v1/lookup", {
    method: "POST", credentials: "omit", referrerPolicy: "no-referrer",
    cache: "no-store",
    headers: { "Authorization": "Bearer " + token,
      "Content-Type": "application/json" },
    body: JSON.stringify({ book: "", lang: SHEETS[lang], form: word }),
  });
  if (r.status === 401) return { problem: "Heim kjenner ikkje nykelen." };
  if (!r.ok) return { problem: "Heim svara " + r.status + "." };
  return { line: await r.json(), late: r.headers.has("X-Late") };
}

browser.runtime.onMessage.addListener((m, sender, answer) => {
  if (m.what === "lookup") {
    lookup(String(m.word), String(m.lang)).then(answer,
      () => answer({ problem: "Heim svarar ikkje." }));
    return true;
  }
  // From the page in the gap to the script round it, in the same tab.
  if (sender.tab && ["card", "height", "shut"].includes(m.what)) {
    browser.tabs.sendMessage(sender.tab.id, m, { frameId: 0 })
      .then(answer, () => answer(null));
    return true;
  }
});
