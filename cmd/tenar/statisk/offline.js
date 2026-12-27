// Lesing utan nett, det sida sjølv gjer: tek med ei bok, held paa det
// ein gjer (svar, kort, leseplass) til tenaren hev fenge det, og hev
// korti som snart fell til liggjande. sw.js gjev sidone.
//
// Alt ein gjer, er hendingar i loggen (SPEC.md). Dei fær nummer fyrst
// naar dei skal sendast, og vert liggjande til tenaren segjer at han hev
// deim, so ei sending som vart burte, kann gaa ein gong til.
window.Fraakopla = (function () {
  "use strict";
  const grunn = document.querySelector('meta[name="grunn"]');
  const GRUNN = grunn ? grunn.content : "";
  const LAGER = "fraakopla", MED = "med:";
  const FRISK = 10 * 60e3; // ms fyrr bunken vert henta paa nytt
  const kanMinnast = "serviceWorker" in navigator && "caches" in window;

  let laust = null; // naar localStorage ikkje finst
  function les() {
    try { return JSON.parse(localStorage.getItem(LAGER)) || {}; }
    catch (e) { return laust || {}; }
  }
  function skriv(t) {
    try { localStorage.setItem(LAGER, JSON.stringify(t)); }
    catch (e) { laust = t; }
  }
  function endra(gjer) { const t = les(); gjer(t); skriv(t); return t; }

  // no er tidi for ago ms sidan, med tidssona lesaren er i:
  // 2026-12-21T08:14:03.120+01:00
  function no(ago) {
    const d = new Date(Date.now() - ago), m = -d.getTimezoneOffset();
    const to = (n) => String(Math.floor(Math.abs(n))).padStart(2, "0");
    return new Date(d.getTime() + m * 60e3).toISOString().slice(0, -1) +
      (m < 0 ? "-" : "+") + to(m / 60) + ":" + to(m % 60);
  }

  // ---- Utboksen ------------------------------------------------------

  // hending legg noko som hende for ago ms sidan i utboksen, og gjev
  // framgangen naar han er send; null naar nettet er burte.
  function hending(h, ago = 0) {
    h.t = no(ago);
    endra((t) => {
      t.ut = t.ut || [];
      if (h.type === "place") { // berre den siste staden i kvar bok
        t.ut = t.ut.filter((g) =>
          g.seq || g.type !== "place" || g.book !== h.book);
      }
      t.ut.push(h);
    });
    return send();
  }

  // fetchAhead hentar sida attum ei lenkja medan peikaren kviler paa henne,
  // og neste kapitlet naar lenkja dit kjem til synes. sw.js held paa ho.
  function fetchAhead() {
    const AHEAD = "a.turn, a[rel=next], a[rel=prev], a.bokrygg, .ledge a";
    const asked = new Map();
    let rest = 0;
    const ask = (a) => {
      const sw = navigator.serviceWorker.controller;
      const url = new URL(a.href, location.href), n = url.pathname;
      if (!sw || url.origin !== location.origin || !navigator.onLine ||
        Date.now() - (asked.get(n) || 0) < 20000) return;
      asked.set(n, Date.now());
      url.hash = "";
      fetch(url.href, { headers: { "X-Ahead": "1" } }).catch(() => {});
    };
    const on = (e) => e.target.closest && e.target.closest(AHEAD);
    document.addEventListener("pointerover", (e) => {
      const a = on(e);
      clearTimeout(rest);
      if (a) rest = setTimeout(ask, 60, a);
    });
    document.addEventListener("pointerdown", (e) => {
      const a = on(e);
      if (a && !e.button) ask(a);
    });
    document.addEventListener("focusin", (e) => {
      if (on(e)) ask(on(e));
    });
    const seen = new IntersectionObserver((all) => all.forEach((x) => {
      if (x.isIntersecting) ask(x.target);
    }));
    document.querySelectorAll("a[rel=next]").forEach((a) =>
      seen.observe(a));
  }

  // ventande er det som ikkje er sendt enno, eldste fyrst.
  function ventande() { return les().ut || []; }

  let paaVeg = null;
  function send() {
    const etter = (paaVeg || Promise.resolve()).then(() =>
      navigator.locks ? navigator.locks.request(LAGER, sendAlt) : sendAlt());
    paaVeg = etter.catch(() => null);
    return paaVeg;
  }

  async function sendAlt() {
    let framgang = null, einsleg = false;
    for (let umgang = 0; umgang < 200; umgang++) {
      const t = endra((t) => {
        if (!t.ut || !t.ut.length) return;
        if (!t.dev) {
          t.dev = "w-" + Array.from(crypto.getRandomValues(
            new Uint8Array(5)), (b) => b.toString(16).padStart(2, "0"))
            .join("");
          t.seq = 0;
        }
        t.ut.forEach((h) => {
          if (!h.seq) { h.dev = t.dev; h.seq = ++t.seq; }
        });
      });
      if (!t.ut || !t.ut.length) return framgang;
      const no = t.ut.slice(0, einsleg ? 1 : 200);
      const r = await fetch(GRUNN + "/api/v1/log", { method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ events: no }),
        signal: AbortSignal.timeout(8000) });
      if (r.ok) {
        const siste = no[no.length - 1].seq;
        endra((t) => { t.ut = t.ut.filter((h) => !h.seq || h.seq > siste); });
        framgang = (await r.json()).progress;
        einsleg = false;
      } else if (r.status === 409) {
        // Tenaren hev færre enn me trudde: tel vidare fraa det han hev.
        const have = (await r.json()).have[t.dev] || 0;
        endra((t) => talUm(t, have));
      } else if (r.status === 400 && !einsleg) {
        einsleg = true; // finn den eine som er galen
      } else if (r.status === 400) {
        console.warn("hendingi vart ikkje teki imot", no[0], await r.text());
        endra((t) => { t.ut.shift(); talUm(t, no[0].seq - 1); });
      } else {
        utlogga(r);
        throw new Error(r.status); // utlogga, eller tenaren er sjuk
      }
    }
    return framgang;
  }

  function talUm(t, fraa) {
    t.seq = fraa;
    t.ut.forEach((h) => { h.dev = t.dev; h.seq = ++t.seq; });
  }

  // utlogga lastar sida paa nytt naar innloggingi er ute. Er ein framleis
  // inne hjaa Nøklar, kjem ein rett attende utan aa trykkja paa noko.
  function utlogga(r) {
    if (r.status !== 401 || document.querySelector("[data-accounts]")) return;
    try {
      const sist = +sessionStorage.getItem("innatt") || 0;
      if (Date.now() - sist < 60e3) return; // aldri i ring
      sessionStorage.setItem("innatt", Date.now());
    } catch (e) { return; }
    location.reload();
  }

  // ---- Bunken --------------------------------------------------------

  // frisk hentar korti som snart fell til. Svaret segjer òg kven som er
  // innlogga: hev nettlesaren noko som høyrer ein annan til, skal det
  // korkje synast eller sendast.
  async function frisk() {
    const r = await fetch(GRUNN + "/cards/deck",
      { signal: AbortSignal.timeout(8000) });
    utlogga(r);
    if (!r.ok || r.redirected) throw new Error(r.status);
    const b = await r.json();
    if (les().lesar && les().lesar !== b.lesar) {
      await rydd();
      knappar();
      hylla();
    }
    endra((t) => { t.lesar = b.lesar; t.bunke = b; t.friskt = Date.now(); });
    if (kanMinnast && b.kort.length) {
      (await caches.open("sett")).add(GRUNN + "/kort").catch(() => {});
    }
    return b;
  }

  // nesteKort er spursmaalet naar tenaren ikkje svarar.
  function nesteKort() {
    const b = les().bunke;
    if (!b) return "";
    const k = b.kort.filter((k) => new Date(k.fell) <= Date.now())
      .sort((a, c) => new Date(a.fell) - new Date(c.fell))[0];
    return k ? k.html : b.tomt;
  }

  // svara flyttar kortet i bunken: eit rett kort er ferdig til tenaren
  // reknar det ut, eit gale kjem att um eit minutt.
  function svara(id, rett) {
    return endra((t) => {
      if (!t.bunke) return;
      t.bunke.kort.forEach((k) => {
        if (k.id === id) k.fell = new Date(Date.now() + 60e3).toISOString();
      });
      if (!rett) return;
      t.bunke.kort = t.bunke.kort.filter((k) => k.id !== id);
      t.bunke.framgang.stjerner++;
      t.bunke.framgang.gjort++;
    }).bunke;
  }

  // ---- Bøker som er med ----------------------------------------------

  const full = (sti) => new URL(sti, location.href).href;
  const stod = (id) => GRUNN + "/offline/" + encodeURIComponent(id);
  const hent = (sti, hovud) => fetch(sti, {
    headers: Object.assign({ "X-Med": "1" }, hovud) }).then((r) => {
      if (!r.ok || r.redirected) throw new Error(sti + ": " + r.status);
      return r;
    });

  async function med() {
    if (!kanMinnast) return new Map();
    const ut = new Map();
    for (const n of await caches.keys()) {
      if (!n.startsWith(MED)) continue;
      const id = n.slice(MED.length);
      const r = await (await caches.open(n)).match(full(stod(id)));
      if (r) ut.set(id, (await r.json()).rev);
    }
    return ut;
  }

  // taMed hentar heile boki. Lista vert lagd inn sist, so ei bok er med
  // fyrst naar alt er det.
  const putBack = new Set(); // lagde att medan dei vart henta
  async function taMed(id, framdrift) {
    putBack.delete(id);
    const liste = await hent(stod(id)), m = await liste.clone().json();
    const c = await caches.open(MED + id);
    const alt = m.sidor.concat(stod(id) + "/lookups");
    let ferdige = 0;
    const kø = alt.slice();
    await Promise.all([1, 2, 3, 4].map(async () => {
      for (let n; (n = kø.shift());) {
        await c.put(full(n), await hent(n));
        framdrift(++ferdige / alt.length);
      }
    }));
    if (putBack.has(id)) {
      await caches.delete(MED + id);
      return;
    }
    await c.put(full(stod(id)), liste);
    wordsAhead(id, true).catch(() => {});
    const sett = await caches.open("sett");
    await Promise.all([GRUNN + "/", GRUNN + "/kort"].map(async (s) =>
      sett.put(full(s), await hent(s, {}))));
    melding();
    if (navigator.storage && navigator.storage.persist) {
      navigator.storage.persist();
    }
  }

  async function leggAtt(id) {
    putBack.add(id);
    await caches.delete(MED + id);
    melding();
    endra((t) => { if (t.ahead) delete t.ahead[id]; });
    fetch(stod(id) + "/lookups", { method: "DELETE" }).catch(() => {});
  }

  // wordsAhead bed tenaren slaa upp alle ordi i ei bok som er med. Det
  // tek timar, so me spyr att sidan, og hentar uppslagi naar han hev
  // spurt um alle, og sidan etter kvart som dei danske artiklane kjem
  // (waiting). just: uppslagi er nett henta.
  async function wordsAhead(id, just) {
    const old = (les().ahead || {})[id] || { ready: 0, asked: 0 };
    if (!just && Date.now() - old.asked < FRISK) return;
    const r = await fetch(stod(id) + "/lookups", { method: "POST" });
    if (!r.ok || r.redirected) return;
    const now = await r.json();
    if (putBack.has(id)) return;
    let ready = just ? 0 : old.ready, waiting = old.waiting || 0;
    if (!now.left && (now.ready !== ready || now.waiting !== waiting)) {
      if (!just) {
        const c = await caches.open(MED + id), s = stod(id) + "/lookups";
        await c.put(full(s), await hent(s));
        melding();
      }
      ready = now.ready;
    }
    if (!now.left || now.waiting > waiting) waiting = now.waiting;
    endra((t) => {
      t.ahead = t.ahead || {};
      t.ahead[id] = { ready, waiting, asked: Date.now() };
    });
  }

  async function allAhead() {
    if (!navigator.onLine) return;
    for (const id of (await med()).keys()) await wordsAhead(id);
  }

  function melding() {
    const sw = navigator.serviceWorker.controller;
    if (sw) sw.postMessage("nytt");
  }

  // vanta slær upp ordi ein spurde um utan nett.
  async function vanta() {
    if (!kanMinnast || !await caches.has("vantar")) return;
    const c = await caches.open("vantar");
    for (const n of await c.keys()) {
      if (!(await fetch(n.url)).ok) return;
      await c.delete(n);
    }
  }

  // rydd tek burt alt som høyrer lesaren til.
  async function rydd() {
    try { localStorage.removeItem(LAGER); } catch (e) { /* inkje der */ }
    laust = null;
    if (!kanMinnast) return;
    for (const n of await caches.keys()) {
      if (!n.startsWith("fast:")) await caches.delete(n);
    }
    melding();
  }

  // ---- Naar biblioteket flyttar --------------------------------------

  // flush sender alt som berre finst i denne nettlesaren, og segjer kva
  // som stend i vegen: "" er ingen ting, "signed out" at ein lyt logga
  // inn fyrst, "trouble" alt anna. Det som høyrer ein annan lesar til,
  // vert liggjande urørt.
  async function flush() {
    const ord = kanMinnast && await caches.has("vantar") &&
      (await (await caches.open("vantar")).keys()).length;
    if (!ventande().length && !ord) return "";
    const r = await fetch(GRUNN + "/cards/deck",
      { signal: AbortSignal.timeout(8000) });
    if (r.status === 401) return "signed out";
    if (!r.ok) return "trouble";
    const lesar = (await r.json()).lesar;
    if (les().lesar && les().lesar !== lesar) return "";
    await send();
    if (ventande().length) return "trouble";
    await vanta().catch(() => {}); // eit ord kann ein slaa upp att
    return "";
  }

  // leave tek burt arbeidaren og sidone paa den gamle adressa, so ingen
  // vert sitjande att med gamle sidor der. Berre det som er vaart: andre
  // tenester kann hava sitt paa same adressa.
  async function leave() {
    if (!kanMinnast) return;
    for (const a of await navigator.serviceWorker.getRegistrations()) {
      if (a.scope === full(GRUNN + "/")) await a.unregister();
    }
    for (const n of await caches.keys()) {
      if (n === "sett" || n.startsWith("fast:") || n.startsWith(MED)) {
        await caches.delete(n);
      }
    }
  }

  // tidy ryddar etter tidi daa biblioteket laag under /bibliotek paa si
  // eiga adressa òg: arbeidaren der, og sidone han gøymde. Dei gjeld ikkje
  // lenger. Utboksen og «vantar» vert liggjande til dei er sende. Er det
  // ein stig her, høyrer resten av adressa andre til, og me rører ingenting.
  async function tidy() {
    if (GRUNN) return;
    for (const a of await navigator.serviceWorker.getRegistrations()) {
      const gamal = new URL(a.scope).pathname;
      if (gamal === "/") continue;
      await a.unregister();
      for (const n of await caches.keys()) {
        if (n !== "sett" && !n.startsWith("fast:") && !n.startsWith(MED)) {
          continue;
        }
        const c = await caches.open(n);
        for (const k of await c.keys()) {
          if (new URL(k.url).pathname.startsWith(gamal)) await c.delete(k);
        }
        if (!(await c.keys()).length) await caches.delete(n);
      }
    }
  }

  // ---- Sida ----------------------------------------------------------

  // knappar set upp «Ta med»; same knappen legg boki att.
  async function knappar() {
    const alle = document.querySelectorAll("[data-med]");
    if (!kanMinnast || !alle.length) return;
    const id = alle[0].dataset.med, har = (await med()).get(id);
    const syn = (tekst, er) => document.querySelectorAll("[data-med]")
      .forEach((k) => {
        k.textContent = tekst;
        k.setAttribute("aria-pressed", er);
        k.hidden = false;
      });
    syn(har ? "Med" : "Ta med", !!har);
    if (har && navigator.onLine) { // er boki endra, tak henne paa nytt
      const m = await hent(stod(id)).then((r) => r.json(), () => null);
      if (m && m.rev !== har && !putBack.has(id)) {
        taMed(id, () => {}).catch(() => {});
      }
    }
  }

  // Den utgaava ein vel, er den hylla syner. Valet ligg i utboksen, so det
  // gjer inkje um sida vert bytt fyrr det er sendt.
  document.addEventListener("click", (e) => {
    const a = e.target.closest("[data-edition]");
    if (a) hending({ type: "edition.set", book: a.dataset.edition });
  });

  document.addEventListener("click", async (e) => {
    const k = e.target.closest("[data-med]");
    if (!k || k.getAttribute("aria-busy")) return;
    const id = k.dataset.med;
    if (k.getAttribute("aria-pressed") === "true") {
      await leggAtt(id);
    } else {
      k.setAttribute("aria-busy", "true");
      try {
        await taMed(id, (d) => {
          k.style.setProperty("--p", Math.round(100 * d) + "%");
        });
      } catch (feil) {
        console.warn(feil);
        await caches.delete(MED + id);
        k.textContent = "Gjekk ikkje";
        k.removeAttribute("aria-busy");
        return;
      }
      k.removeAttribute("aria-busy");
    }
    knappar();
  });

  // Paa hylla ser ein kva som er med, naar nettet er burte.
  async function hylla() {
    if (!document.querySelector(".bib")) return;
    const ider = Array.from((await med()).keys());
    document.querySelectorAll(".bib a[href]").forEach((a) => {
      const s = a.pathname.slice(GRUNN.length).split("/");
      const id = s[1] === "del" ? "grammatik" : decodeURIComponent(s[2] || "");
      a.classList.toggle("med", ider.includes(id));
    });
  }

  function nett(er) {
    document.documentElement.classList.toggle("utan-nett", !er);
  }

  async function start() {
    hylla();
    knappar();
    allAhead().catch(() => {});
    const t = les();
    if (!(t.ut && t.ut.length) && t.friskt > Date.now() - FRISK &&
      navigator.onLine && !document.querySelector(".bib")) return;
    try {
      await frisk();
      nett(true);
      await send();
      await vanta();
    } catch (e) { nett(false); }
  }

  // Innloggingssida er ikkje lesaren si; der skal ingen ting i gang.
  if (!document.querySelector("[data-accounts]")) {
    if (kanMinnast) {
      // Nettlesaren kann drygja lenge med ein ny arbeidar; me spør um
      // honom med ein gong, og teiknar um att naar han segjer han er
      // ferdig. Er tenaren nett starta um att, gjeng den fyrste spurnaden
      // gjerne paa eit daudt samband, og nettlesaren prøver ikkje att.
      const kvil = (ms) => new Promise((ok) => setTimeout(ok, ms));
      tidy().catch((e) => console.warn(e))
        .then(() => navigator.serviceWorker.register(GRUNN + "/sw.js",
          { scope: GRUNN + "/", updateViaCache: "none" }))
        .then((r) => r.update()
          .catch(() => kvil(1000).then(() => r.update()))
          .catch(() => kvil(3000).then(() => r.update())))
        .catch(() => {});
      navigator.serviceWorker.addEventListener("message", () => {
        hylla();
        knappar();
      });
    }
    if (kanMinnast) fetchAhead();
    addEventListener("online", start);
    // Ei fane som hev lege lenge, kann vera utlogga.
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") start();
    });
    addEventListener("offline", () => nett(false));
    const bib = document.querySelector(".bib");
    if (bib) { // hylla.js byter ut hylla naar ein sorterar og leitar
      new MutationObserver(hylla).observe(bib,
        { childList: true, subtree: true });
    }
    // Den som loggar ut, tek med seg sitt: det som ikkje er sendt, vert
    // sendt, og so vert alt rudt burt.
    document.addEventListener("submit", async (e) => {
      if (!e.target.action || !e.target.action.endsWith("/logout")) return;
      e.preventDefault();
      await Promise.race([send(), new Promise((r) => setTimeout(r, 3000))]);
      await rydd();
      e.target.submit();
    });
    start();
  }

  return { hending, ventande, nesteKort, svara, utlogga, flush, leave };
})();
