// Leseplassen: framgangslina i stonga fylgjer rullingi, staden vert
// lagra hjaa tenaren, og knappen med namnet paa delen opnar
// innhaldslista i rifta.
//
// Medan ein rullar, vert berre eitt maal lese (arket) og eitt sett
// (biten av lina ein er paa). Staden vert funnen fyrst naar ein stoggar.
(function () {
  "use strict";

  var grunnMerke = document.querySelector('meta[name="grunn"]');
  var GRUNN = grunnMerke ? grunnMerke.content : "";

  var KVIL = 900;    // ms etter siste rulling fyrr staden vert lagra
  var FYRST = 4000;  // ms paa sida fyrr ein hev byrja aa lesa henne
  var bok, del, bitar, fyre, alt, sist, timar;

  function linja() { return document.getElementById("linja"); }
  function arket() {
    return document.querySelector("#innhald .bolk, .stykkeark[data-del]");
  }
  function stong() {
    return document.querySelector(".hylletopp").getBoundingClientRect()
      .bottom;
  }

  // les tek boki og delen or stonga; htmx byter henne i Grammatikken.
  function les() {
    var l = linja();
    clearTimeout(timar);
    bok = null;
    if (!l || !arket() || +l.dataset.del < 0) return;
    bok = l.dataset.bok;
    del = +l.dataset.del;
    bitar = l.children;
    fyre = alt = 0;
    Array.prototype.forEach.call(bitar, function (b, i) {
      var n = +b.style.getPropertyValue("--n") || 0;
      alt += n;
      if (i < del) fyre += n;
    });
    sist = "";
    teikn();
    timar = setTimeout(lagra, FYRST);
  }

  // brok er kor mykje av arket som er lese: 0 naar toppen syner, 1 naar
  // botnen gjer det.
  function brok() {
    var r = arket().getBoundingClientRect(), t = stong();
    var veg = r.height - (innerHeight - t);
    if (veg <= 0) return 1;
    return Math.max(0, Math.min(1, (t - r.top) / veg));
  }

  function riftOpen() { return !!window.Rift && Rift.open(); }

  function teikn() {
    if (!bok || riftOpen()) return;
    var b = brok(), no = bitar[del];
    no.style.setProperty("--p", (b * 100).toFixed(1) + "%");
    var n = +no.style.getPropertyValue("--n") || 0;
    var p = document.getElementById("prosent");
    var t = " · " + Math.round(100 * (fyre + n * b) / (alt || 1)) + " %";
    if (p && p.textContent !== t) p.textContent = t;
  }

  // fyrsteSynt er nummeret paa den fyrste blokka med ei heil line under
  // stonga. Blokkene stend i rekkja, so ein kann halvera seg fram.
  function fyrsteSynt(blokker) {
    var grense = stong() +
      (parseFloat(getComputedStyle(arket()).lineHeight) || 30);
    var a = 0, b = blokker.length - 1;
    while (a < b) {
      var m = (a + b) >> 1;
      if (blokker[m].getBoundingClientRect().bottom > grense) b = m;
      else a = m + 1;
    }
    return a;
  }

  // nummeret ein er ved, slik boki sjølv tel: prenta side, paragraf
  // eller strofe. 0 naar boki ikkje tel.
  function nummer(blokker, i) {
    var sider = arket().querySelectorAll(".sidetal");
    if (sider.length) {
      var t = stong() + 40, nr = +sider[0].dataset.side - 1;
      for (var j = 0; j < sider.length; j++) {
        if (sider[j].getBoundingClientRect().top > t && j) break;
        nr = +sider[j].dataset.side;
      }
      return nr;
    }
    for (; i >= 0; i--) {
      var m = /^[ps](\d+)$/.exec(blokker[i].id);
      if (m) return +m[1];
    }
    return 0;
  }

  function staden() {
    var b = brok();
    var blokker = arket().children, i = fyrsteSynt(blokker);
    return new URLSearchParams({ bok: bok, del: del, brok: b.toFixed(4),
      merke: b === 0 ? "" : blokker[i].id || "b" + i,
      blokk: blokker[i].dataset.b || blokker[i].id,
      nr: nummer(blokker, i) });
  }

  // lagra sender staden, um han er ein annan enn sist. Naar sida vert
  // gøymd, lyt nettlesaren taka seg av sendingi sjølv.
  function lagra(gøymd) {
    clearTimeout(timar);
    if (!bok || riftOpen()) return;
    var s = staden(), t = s.toString();
    if (t === sist) return;
    sist = t;
    if (!navigator.onLine) {
      seinare(s);
    } else if (gøymd === true && navigator.sendBeacon) {
      navigator.sendBeacon(GRUNN + "/leseplass", s);
    } else {
      fetch(GRUNN + "/leseplass", { method: "POST", body: s })
        .catch(function () { seinare(s); });
    }
  }

  // seinare legg staden i utboksen; tenaren fær honom naar nettet er
  // attende (offline.js).
  function seinare(s) {
    Fraakopla.hending({ type: "place", book: bok, part: "a" + (del + 1),
      block: s.get("blokk"), frac: +s.get("brok"), n: +s.get("nr") });
  }

  var ventar = false, rulla = false;
  addEventListener("scroll", function () {
    if (!bok) return;
    rulla = true;
    clearTimeout(timar);
    timar = setTimeout(lagra, KVIL);
    if (ventar) return;
    ventar = true;
    requestAnimationFrame(function () { ventar = false; teikn(); });
  }, { passive: true });
  addEventListener("resize", teikn);
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "hidden" && rulla) lagra(true);
  });

  // ---- Attende til staden --------------------------------------------
  // Ei blokk heiter id-en sin («a3.b17»), og stundom hev ho eit anna
  // anker attaat. Eldre bokmerke hev «b» og nummeret i arket.
  function attende() {
    var h = location.hash.slice(1), m = /^b(\d+)$/.exec(h);
    var e = m ? arket() && arket().children[+m[1]]
      : /^a\d+\.b\d+$/.test(h) &&
        document.querySelector('[id="' + h + '"],[data-b="' + h + '"]');
    if (e) e.scrollIntoView({ block: "start" });
    return !!e;
  }
  if (attende() && document.fonts) {
    // Skrifti kann koma etterpaa og flytta teksten.
    document.fonts.ready.then(function () { if (!riftOpen()) attende(); });
  }

  // ---- Innhaldslista -------------------------------------------------
  document.addEventListener("click", function (e) {
    var k = e.target.closest("[data-innhald]");
    var liste = document.getElementById("innhaldsliste");
    if (!k || !liste || !window.Rift || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    if (Rift.eigar() === "innhald") { Rift.lukk(); return; }
    var r = Rift.opne({ punkt: true }, function (inn) {
      inn.innerHTML = liste.innerHTML;
      var i = inn.querySelector(".no .linja i");
      if (i) i.style.setProperty("--p",
        bitar[del].style.getPropertyValue("--p"));
    }, { eigar: "innhald", vedLukk: function () {
      k.setAttribute("aria-expanded", "false");
    } });
    if (!r) { location.href = k.href; return; }
    k.setAttribute("aria-expanded", "true");
  });

  document.addEventListener("htmx:afterSettle", les);
  document.addEventListener("htmx:historyRestore", les);
  les();
})();
