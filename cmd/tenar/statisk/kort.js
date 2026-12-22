// Øvingi, etter reglane i Gehør: svaret tel paa trykket (eller tasten
// 1–4), utan stadfesting. Fyrr svaret er berre gult (stjernefargen) i
// bruk; grønt og raudt kjem fyrst naar svaret er gjeve. Rett svar gjev
// ei stjerne som blinkar; so kjem neste kort av seg sjølv.
(function () {
  "use strict";

  var grunnMerke = document.querySelector('meta[name="grunn"]');
  var GRUNN = grunnMerke ? grunnMerke.content : "";
  function veg(sti) { return GRUNN + sti; }

  var rom = document.getElementById("sporsmaal");
  var blink = document.querySelector(".stjerneblink");
  var t0 = 0;
  var ventar = null;
  var sendt = Promise.resolve(); // det siste svaret, paa veg til tenaren

  function neste() {
    ventar = null;
    // Tenaren lyt ha svaret fyrr han kann velja det neste kortet. Utan
    // nett kjem kortet or bunken (fraakopla.js).
    sendt.then(function () {
      return fetch(veg("/kort/neste"),
        { signal: AbortSignal.timeout(6000) });
    }).then(function (r) {
      if (!r.ok || r.redirected) throw new Error(r.status);
      return r.text();
    }).catch(Fraakopla.nesteKort)
      .then(function (html) {
        rom.innerHTML = html;
        t0 = performance.now();
      });
  }

  function framgang(j) {
    Object.keys(j).forEach(function (k) {
      var el = document.querySelector('[data-f="' + k + '"]');
      if (el) el.textContent = j[k];
    });
    var eining = document.querySelector(".dageining");
    if (eining) eining.textContent = j.dagar === 1 ? "dag" : "dagar";
  }

  function svar(knapp) {
    var sp = knapp.closest(".sporsmaal");
    if (!sp || sp.classList.contains("svara")) return;
    // Den som les høgt, brukar den tidi han treng.
    var ms = "untimed" in sp.dataset ? 0
      : Math.round(performance.now() - t0);
    var rett = knapp.dataset.rett === "1";
    sp.classList.add("svara");
    knapp.classList.add(rett ? "rett" : "feil");
    sp.querySelectorAll('.svarval[data-rett="1"]').forEach(function (b) {
      b.classList.add("rett");
    });
    var hol = sp.querySelector(".hol");
    if (hol) {
      hol.textContent = hol.dataset.ord;
      hol.classList.add(rett ? "rett" : "feil");
    }
    if (rett && blink) {
      blink.classList.remove("blinkar");
      void blink.offsetWidth; // start animasjonen paa nytt
      blink.classList.add("blinkar");
    }
    var bunke = Fraakopla.svara(sp.dataset.id, rett);
    // data-rett er berre til fargen; tenaren finn sjølv ut um det er rett.
    sendt = Fraakopla.hending({ type: "answer", card: sp.dataset.id,
      choices: Array.from(sp.querySelectorAll(".svarval"),
        function (b) { return b.dataset.val; }),
      chose: knapp.dataset.val, right: rett, ms: ms
    }).then(function (j) { framgang(j || bunke && bunke.framgang || {}); });
    ventar = setTimeout(neste, rett ? 700 : 1800);
  }

  rom.addEventListener("click", function (e) {
    var b = e.target.closest(".svarval");
    if (b) { svar(b); return; }
    // Etter eit feil svar kann ein trykkja seg vidare med ein gong.
    if (ventar && rom.querySelector(".svara")) {
      clearTimeout(ventar);
      neste();
    }
  });

  document.addEventListener("keydown", function (e) {
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    var b = rom.querySelector('.svarval[data-tast="' + e.key + '"]');
    if (b) { e.preventDefault(); svar(b); }
  });

  neste();
})();
