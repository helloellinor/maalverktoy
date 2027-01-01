// Tenestearbeidaren: gjev sidone or minnet naar nettet er burte.
//
// Nettet gjeng alltid fyrst, so ein ser det nyaste naar ein kann. Svarar
// det ikkje, kjem sida or minnet: fyrst boki ein hev med seg (offline.js
// tek henne), so sidone ein hev vore paa. Berre lesesidone vert gøymde,
// og berre naar dei er rette svar; innlogging og lesarsida aldri.
//
// OPPSETT (grunn, utg, filer) kjem fraa tenaren, offline.go.
"use strict";

const { grunn: GRUNN, utg: UTG, filer: FILER } = OPPSETT;
const FAST = "fast:" + UTG;  // stilark, skrift og skript
const SETT = "sett";         // sidone ein hev vore paa
const VANTAR = "vantar";     // ord ein spurde um utan nett
const MED = "med:";          // + boki
const FRIST = 4000;          // ms nettet fær naar me hev sida sjølve
const LANGFRIST = 25000;     // ms elles; eit uppslag kann taka si tid
const KVIL = 15000;          // ms fyrr me prøver eit daudt nett att
const SETTMEST = 550;        // umslagi paa hylla tek kring hundrad
const COVER = /^\/bok\/[^/]+\/(thumb|front)$/;
const LESESIDOR = new RegExp("^/(|kort|soga|ord|articles|marks|oldwords|" +
  "(statisk|ibsen|bok|del|rolle|paragraf|articles|sound|marks)/.+)$");

// Ryk sambandet éin gong, skal ikkje heile arbeidaren falla burt.
addEventListener("install", (e) => {
  const kvil = (ms) => new Promise((ok) => setTimeout(ok, ms));
  const alt = () => caches.open(FAST).then((c) => c.addAll(FILER));
  e.waitUntil(alt().catch(() => kvil(1000).then(alt))
    .catch(() => kvil(3000).then(alt)).then(() => skipWaiting()));
});

addEventListener("activate", (e) => {
  e.waitUntil(caches.keys().then((alle) => Promise.all(alle
    .filter((n) => n.startsWith("fast:") && n !== FAST)
    .map((n) => caches.delete(n)))).then(nyeNamn)
    .then(() => clients.claim()).then(() => clients.matchAll())
    .then((alle) => alle.forEach((s) => s.postMessage("nytt"))));
});

// Fyrr 22. desember 2026 heitte /offline/x/lookups /med/x/ord, og
// offline.js fraakopla.js. Bøker som vart tekne med fyrr det, skal
// framleis vera med. nyeNamn og gamaltSkript kann ut naar ingen hev deim.
async function nyeNamn() {
  for (const n of await caches.keys()) {
    if (!n.startsWith(MED)) continue;
    const c = await caches.open(n);
    for (const gamal of await c.keys()) {
      const u = new URL(gamal.url), s = stig(u);
      if (!s.startsWith("/med/")) continue;
      u.pathname = GRUNN + s.replace("/med/", "/offline/")
        .replace(/\/ord$/, "/lookups");
      if (!await c.match(u.href)) await c.put(u.href, await c.match(gamal));
      await c.delete(gamal);
    }
  }
}

function gamaltSkript(req, url) {
  if (stig(url) !== "/statisk/fraakopla.js") return req;
  url.pathname = GRUNN + "/statisk/offline.js";
  return new Request(url.href);
}

// offline.js segjer fraa naar noko i minnet er bytt eller rudt burt.
addEventListener("message", () => {
  uppslag.clear();
  ahead.clear();
  nedeTil = 0;
});

// ahead er sidone peikaren er paa veg til (offline.js). Kvar vert nytta
// éin gong, og berre medan ho er fersk.
const ahead = new Map();
const FRESH = 30000; // ms

function fetchAhead(req, url) {
  const n = nykel(req), page = fetch(req.url, { credentials: "include" });
  ahead.set(n, { page, time: Date.now() });
  while (ahead.size > 6) ahead.delete(ahead.keys().next().value);
  // Vevlesaren skal ikkje ha sida, berre vita at ho er komi.
  return page.then(() => new Response(null, { status: 204 }), () => {
    ahead.delete(n);
    return new Response(null, { status: 204 });
  });
}

async function takeAhead(req) {
  const n = nykel(req), a = ahead.get(n);
  if (req.mode !== "navigate" || !a) return null;
  ahead.delete(n);
  if (Date.now() - a.time > FRESH) return null;
  const r = await a.page.catch(() => null);
  return r && r.ok && !r.redirected ? r : null;
}

let nedeTil = 0;
const uppslag = new Map(); // boki -> uppslagi hennar

const stig = (url) => url.pathname.slice(GRUNN.length);

// nykel: htmx fær eit brotstykke der ein annan fær heile sida.
function nykel(req) {
  const hx = req.headers.get("HX-Request") ? "hx" : "";
  const u = new URL(req.url);
  u.hash = "";
  if (hx) u.searchParams.set("_", hx);
  return u.href;
}

// bokAv er boki ei sida høyrer til.
function bokAv(url) {
  const [, slag, id] = stig(url).split("/");
  if (slag === "del" || slag === "paragraf") return "grammatik";
  if (["ord", "soga", "sound"].includes(slag)) {
    return url.searchParams.get("bok");
  }
  return id && decodeURIComponent(id);
}

async function minnet(req, url) {
  // Eitt og eitt med namn: leitar ein i alt, finn ein òg lappane i
  // VANTAR. (cacheName lagar ikkje boki, slik open gjer.)
  for (const cacheName of [MED + bokAv(url), SETT]) {
    const c = await caches.match(nykel(req), { cacheName });
    if (c) return c;
  }
  // Ei gøymd sida kann spyrja etter ei fil med eit gamalt merke.
  if (stig(url).startsWith("/statisk/")) {
    return caches.match(req.url, { cacheName: FAST, ignoreSearch: true });
  }
}

async function gøym(req, url, svar) {
  if (stig(url).startsWith("/statisk/")) {
    return (await caches.open(FAST)).put(nykel(req), svar);
  }
  const med = MED + bokAv(url), n = nykel(req);
  if (await caches.match(n, { cacheName: med })) {
    return (await caches.open(med)).put(n, svar);
  }
  const c = await caches.open(SETT);
  await c.delete(n); // det sist sedde stend sist
  await c.put(n, svar);
  const alle = await c.keys();
  for (const gamal of alle.slice(0, Math.max(0, alle.length - SETTMEST))) {
    await c.delete(gamal);
  }
}

addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (e.request.method !== "GET" || url.origin !== location.origin ||
    !url.pathname.startsWith(GRUNN + "/") || !LESESIDOR.test(stig(url)) ||
    e.request.headers.get("X-Med")) return;
  e.respondWith(e.request.headers.get("X-Ahead")
    ? fetchAhead(e.request, url) : svar(e, url));
});

async function svar(e, url) {
  const req = gamaltSkript(e.request, url);
  // Ei fil med merke i adressa skifter aldri (assets.go).
  const merkt = url.searchParams.has("v");
  if (stig(url).startsWith("/statisk/") && merkt) {
    const fast = await caches.match(req.url, { cacheName: FAST });
    if (fast) return fast;
  }
  const eige = await minnet(req, url);
  // Det gjer ikkje eit umslag heller (covers.go).
  if (eige && merkt && COVER.test(stig(url))) return eige;
  if (eige && Date.now() < nedeTil) return eige;
  try {
    const nett = takeAhead(req).then((r) => r || fetch(req));
    nett.catch(() => {}); // han kann koma til kort etter fristen
    // Eit nett som heng, segjer aldri ifraa sjølv.
    const kort = eige || Date.now() < nedeTil ||
      stig(url).startsWith("/paragraf/");
    const r = await Promise.race([nett, new Promise((_, nei) =>
      setTimeout(nei, kort ? FRIST : LANGFRIST, new Error("seint")))]);
    // Framdøra svarar 502 naar lesaren bak henne er nede.
    if (r.status >= 500 && eige) return eige;
    if (r.ok && !r.redirected && r.type === "basic") {
      const kopi = r.clone();
      e.waitUntil(gøym(req, url, kopi).catch(() => {}));
    }
    nedeTil = 0;
    return r;
  } catch (feil) {
    nedeTil = Date.now() + KVIL;
    return eige || utan(req, url);
  }
}

// utan er svaret naar korkje nettet eller minnet hev sida.
async function utan(req, url) {
  const s = stig(url);
  if (s === "/ord") return ordUtanNett(url);
  if (s.startsWith("/paragraf/")) {
    const m = await medfil("grammatik", "");
    if (m && m.omveg[url.pathname]) {
      return Response.redirect(new URL(m.omveg[url.pathname], url), 303);
    }
  }
  if (s === "/") {
    const heim = await caches.match(new URL(GRUNN + "/", url).href,
      { cacheName: SETT });
    if (heim) return heim;
  }
  if (req.mode !== "navigate") return Response.error();
  return new Response(`<!doctype html><html lang="nn"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="grunn" content="${GRUNN}"><title>Utan nett</title>
<script src="${GRUNN}/statisk/drakt.js"></script>
<link rel="stylesheet" href="${GRUNN}/statisk/stil.css">
<link rel="stylesheet" href="${GRUNN}/statisk/bibliotek.css">
<body class="kort-sida"><main class="oving"><div
class="sporsmaal papir tomt apparat"><p>Du er utan nett, og denne sida er
ikkje med.</p><a class="knapp" href="${GRUNN}/">Bibliotek</a></div></main>`,
  { status: 503, headers: { "Content-Type": "text/html; charset=utf-8" } });
}

async function medfil(bok, del) {
  const r = await caches.match(new URL(GRUNN + "/offline/" +
    encodeURIComponent(bok) + del, location.href).href,
  { cacheName: MED + bok });
  return r ? r.json() : null;
}

// rettOrd gjer det same som rettOrd i uppslag.go.
function rettOrd(o) {
  const r = Array.from(o.trim().replaceAll("ſ", "s"));
  const hale = r.slice(1).join("");
  return r.length > 1 && hale.toLowerCase() === hale
    ? r[0].toLowerCase() + hale : r.join("");
}

async function ordUtanNett(url) {
  const bok = url.searchParams.get("bok");
  if (!uppslag.has(bok)) uppslag.set(bok, await medfil(bok, "/lookups"));
  const u = uppslag.get(bok);
  if (!u) return Response.error();
  const ord = rettOrd(url.searchParams.get("ord") || "");
  const slag = u.slag[url.searchParams.get("maal") || ""] || u.slag[""];
  const html = u.ord[slag + "|" + ord];
  if (!html) { // hugs det, og slaa det upp naar nettet er attende
    url.searchParams.delete("block"); // same ordet éin gong
    url.searchParams.delete("nth");
    await (await caches.open(VANTAR)).put(url.href, new Response(""));
  }
  const esc = ord.replace(/[&<>"]/g, (c) => "&#" + c.charCodeAt(0) + ";");
  return new Response(html || u.vantar.replaceAll("\u0001", esc),
    { headers: { "Content-Type": "text/html; charset=utf-8" } });
}
