// Leseplassen: prosenten fylgjer rullingi, staden vert lagra hjaa
// tenaren, og innhaldslista fell ned fraa ryggen.
//
// Medan ein rullar, vert berre eitt maal lese (arket) og eitt sett
// (lengdi paa lina). Staden vert funnen fyrst naar ein stoggar, og berre
// naar lesaren sjølv hev rulla: ei side som berre er opna, segjer ikkje at
// ein las der, og skal ikkje gjelda framum det telefonen saag sidan.
(function () {
  "use strict";

  var grunnMerke = document.querySelector('meta[name="grunn"]');
  var GRUNN = grunnMerke ? grunnMerke.content : "";

  var KVIL = 900;    // ms etter siste rulling fyrr staden vert lagra
  var bok, del, fyre, ord, alt, sist, timar;
  var rulla = 0;     // naar lesaren sist rulla delen; 0 er aldri

  function linja() { return document.getElementById("linja"); }
  function arket() {
    return document.querySelector(".bolk, .stykkeark[data-del]");
  }
  var volume = document.querySelector(".volume");
  var bar = document.querySelector(".bokstong");
  // under er kvar stonga endar no; ho kann vera burte.
  function under() {
    return bar ? Math.max(0, bar.getBoundingClientRect().bottom) : 0;
  }
  function les() {
    var l = linja();
    if (!l || !arket() || +l.dataset.del < 0) return;
    bok = l.dataset.bok;
    del = +l.dataset.del;
    fyre = +l.dataset.before;
    ord = +l.dataset.part;
    alt = +l.dataset.all || 1;
    sist = "";
    teikn();
  }

  // brok er kor mykje av arket som er lese: 0 naar toppen syner, 1 naar
  // botnen gjer det.
  function brok() {
    var r = arket().getBoundingClientRect();
    var veg = r.height - innerHeight;
    if (veg <= 0) return 1;
    return Math.max(0, Math.min(1, -r.top / veg));
  }

  function riftOpen() { return !!window.Rift && Rift.open(); }

  function teikn() {
    if (!bok || riftOpen()) return;
    var p = 100 * (fyre + ord * brok()) / alt;
    linja().firstElementChild.style.width = p.toFixed(2) + "%";
    var t = Math.round(p) + " %", e = document.getElementById("prosent");
    if (e.textContent !== t) e.textContent = t;
  }

  // blokkene er borni av arket, utan remsa til ei note (notes.js).
  function blokkene() {
    return arket().querySelectorAll(":scope > :not(.note-strip)");
  }

  // fyrsteSynt er nummeret paa den fyrste blokka med ei heil line i
  // vindauget. Blokkene stend i rekkja, so ein kann halvera seg fram.
  function fyrsteSynt(blokker) {
    var grense = under() +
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
      var t = under() + 40, nr = +sider[0].dataset.side - 1;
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
    var blokker = blokkene(), i = fyrsteSynt(blokker), e = blokker[i];
    // I tvo spaltor (saman.js) gjeld blokki i boki sjølv.
    var par = window.Saman && arket().matches(".saman");
    if (par) e = Saman.at(e, under() + 30);
    return new URLSearchParams({ bok: bok, del: del, brok: b.toFixed(4),
      merke: b === 0 ? "" : e.id || (par ? "" : "b" + i),
      blokk: e.dataset.b || e.id,
      nr: nummer(blokker, i) });
  }

  // lagra sender staden, um han er ein annan enn sist. Naar sida vert
  // gøymd, lyt nettlesaren taka seg av sendingi sjølv.
  function lagra(gøymd) {
    clearTimeout(timar);
    if (!bok || !rulla || riftOpen()) return;
    var s = staden(), t = s.toString();
    if (t === sist) return;
    sist = t;
    // Klokka aat tenaren gjeld, so han fær kor lenge det er sidan.
    var ago = Math.max(0, Date.now() - rulla);
    s.set("ago", ago);
    if (!navigator.onLine) {
      seinare(s, ago);
    } else if (gøymd === true && navigator.sendBeacon) {
      navigator.sendBeacon(GRUNN + "/leseplass", s);
    } else {
      fetch(GRUNN + "/leseplass", { method: "POST", body: s })
        .then(function (r) { if (r.status === 401) throw new Error(401); })
        .catch(function () { seinare(s, ago); });
    }
  }

  // seinare legg staden i utboksen; tenaren fær honom naar nettet er
  // attende (offline.js).
  function seinare(s, ago) {
    Fraakopla.hending({ type: "place", book: bok, part: "a" + (del + 1),
      block: s.get("blokk"), frac: +s.get("brok"), n: +s.get("nr") }, ago);
  }

  // eigi segjer um det er lesaren som rullar, og ikkje eit skript.
  function eigi() {
    return touched && Date.now() >= jumping && !riftMoves();
  }

  var ventar = false;
  addEventListener("scroll", function () {
    if (!bok) return;
    if (eigi() && !riftOpen()) {
      rulla = Date.now();
      clearTimeout(timar);
      timar = setTimeout(lagra, KVIL);
    }
    if (ventar) return;
    ventar = true;
    requestAnimationFrame(function () { ventar = false; teikn(); });
  }, { passive: true });
  addEventListener("resize", teikn);
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "hidden" && rulla) lagra(true);
  });

  // Berre det lesaren sjølv rullar, tel: skript som flyttar sida, sender
  // «jump» fyrst.
  var touched = false, jumping = 0;
  function riftMoves() { return !!document.querySelector(".rift:not(.open)"); }

  ["wheel", "touchstart", "keydown", "pointerdown"].forEach(function (n) {
    addEventListener(n, function () { touched = true; },
      { passive: true, capture: true });
  });
  document.addEventListener("jump", function () {
    jumping = Date.now() + 600;
  });

  // ---- Stonga gjeng undan --------------------------------------------
  // Rullar ein nedyver, gjeng stonga upp or vindauget, og ho kjem att
  // naar ein rullar uppyver, er øvst paa sida eller tek i henne med
  // tastaturet. Flyttar eit skript sida, stend ho som ho stod.
  var DOWN = 24, UP = 12; // pikslar i same leidi fyrr noko hender
  var from = scrollY, at = scrollY;

  function show() { bar.classList.remove("away"); }

  function slide() {
    var end = document.documentElement.scrollHeight - innerHeight;
    // Safari let sida sprette utyver endane; det er ikkje rulling.
    var y = Math.max(0, Math.min(end, scrollY));
    if (!eigi()) {
      from = at = y;
      return;
    }
    if ((y > at) !== (at > from)) from = at; // ein snudde
    at = y;
    if (y < bar.offsetHeight || from - y > UP) show();
    else if (y - from > DOWN && !open() &&
      !bar.querySelector(":focus-visible")) bar.classList.add("away");
  }

  if (bar) {
    addEventListener("scroll", slide, { passive: true });
    // Er stonga ikkje framme naar tabulatoren kjem til henne, rullar
    // nettlesaren sida for aa finna knappen.
    document.addEventListener("keydown", function (e) {
      if (e.key !== "Tab" || !bar.classList.contains("away")) return;
      bar.style.transition = "none";
      show();
      void bar.offsetHeight;
      bar.style.transition = "";
    }, true);
  }

  // Stilarket kann ikkje vita kor høg stonga er: ho kjem av kor lange
  // namni er. Arket lyt òg vita kor høgt det som stend nedst i margen
  // hans, er.
  function measure() {
    if (bar) document.documentElement.style.setProperty("--bar",
      bar.offsetHeight + "px");
    var foot = volume && volume.querySelector(".folio");
    if (foot) volume.style.setProperty("--foot", foot.offsetHeight + "px");
  }
  measure();
  var measured = document.querySelectorAll(".bokstong, .volume > .folio");
  if (window.ResizeObserver) {
    var watcher = new ResizeObserver(measure);
    measured.forEach(function (e) { watcher.observe(e); });
  } else {
    addEventListener("resize", measure);
  }

  // ---- Attende til staden --------------------------------------------
  // Ei blokk heiter id-en sin («a3.b17»), og stundom hev ho eit anna
  // anker attaat. Eldre bokmerke hev «b» og nummeret i arket.
  function attende() {
    var h = location.hash.slice(1), m = /^b(\d+)$/.exec(h);
    var e = m ? arket() && blokkene()[+m[1]]
      : /^a\d+\.b\d+$/.test(h) &&
        document.querySelector('[id="' + h + '"],[data-b="' + h + '"]');
    // Ei blokk i bitar hev ingi rute sjølv (saman.js).
    if (e && e.matches(".cut")) e = e.firstElementChild;
    if (e) {
      jumping = Date.now() + 600;
      e.scrollIntoView({ block: "start" });
    }
    return !!e;
  }
  if (attende() && document.fonts) {
    // Skrifti kann koma etterpaa og flytta teksten.
    document.fonts.ready.then(function () { if (!riftOpen()) attende(); });
  }

  // ---- Innhaldslista -------------------------------------------------
  // <details> opnar og let att sjølv. Her er det som gjer henne til ei
  // luke: ho fyller rommet under ryggen, syner staden ein er paa, og vert
  // att naar ein trykkjer attmed, gjeng ut or henne eller trykkjer Escape.
  function open() { return document.querySelector(".spine[open]"); }
  function latAtt() {
    var o = open();
    if (o) o.open = false;
    return o;
  }

  function maalRommet() {
    var o = open(), c = o && o.querySelector(".contents");
    if (!c) return;
    c.style.setProperty("--room", Math.max(160,
      innerHeight - c.getBoundingClientRect().top - 12) + "px");
  }

  // toggle bobler ikkje.
  document.addEventListener("toggle", function (e) {
    if (!e.target.matches(".spine") || !e.target.open) return;
    maalRommet();
    var c = e.target.querySelector(".contents");
    var no = c.querySelector("[aria-current=page]");
    // Fær rada rom utan aa rulla, stend lista frå toppen.
    if (!no || no.getBoundingClientRect().bottom <
        c.getBoundingClientRect().bottom) return;
    c.scrollTop += no.getBoundingClientRect().top -
      c.getBoundingClientRect().top - c.clientHeight / 3;
  }, true);
  addEventListener("resize", maalRommet);

  // Eit trykk i teksten medan lista er open, let henne berre att; ordet
  // under fingeren vert ikkje slege upp.
  document.addEventListener("click", function (e) {
    var o = open();
    if (!o || o.contains(e.target)) return;
    o.open = false;
    if (e.target.closest("a, button, input, label")) return;
    e.preventDefault();
    e.stopPropagation();
  }, true);
  document.addEventListener("keydown", function (e) {
    var o = e.key === "Escape" && latAtt();
    if (!o) return;
    e.stopPropagation(); // rifta under vert ståande
    o.querySelector("summary").focus();
  }, true);
  document.addEventListener("focusout", function (e) {
    var o = open();
    if (o && e.relatedTarget && o.contains(e.target) &&
        !o.contains(e.relatedTarget)) o.open = false;
  });
  // Kjem ein attende til sida, stend lista att.
  addEventListener("pagehide", latAtt);

  les();
})();
