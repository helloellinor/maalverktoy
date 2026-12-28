// Kortet til eit ord: tydingi, fanone og flisene. Lesaren (bibliotek.js)
// syner det i rifta i ei bok, og utvidingi i Safari (safari/rift) paa kva
// sida som helst, med ein kopi av denne fili. HTML-en kjem fraa tenaren
// (ord.html); her stend berre korleis kortet verkar.
//
// start(word, buttons) er HTML-en til kortet medan ein ventar; buttons er
// HTML-en til knappar um noko anna enn ordet. Naar han ligg i box, hentar
// open(box, host) resten. host er sida ikring:
//   word(shown)    HTML-en til kortet; shown: umgangen det alt syner
//   story(quotes)  HTML-en til dei andre flisene
// og, um sida hev det:
//   sound()        HTML-en til uttalen
//   press(button)  trykk paa ein av buttons
//   block          blokki ordet stend i
//   there()        um kortet framleis er ope
//   desk(n, chosen, click)  tvo spaltor utanfor kortet til n flisar, eller
//                  null; chosen er kor mange lesaren hev valt
//   store          { get, set } til det lesaren vel
// Er noko gale, er det paa kortet det feilen hev i «words», eller ein strek.
(function () {
  "use strict";

  function esc(s) {
    return s.replace(/[&<>"]/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c];
    });
  }

  // Ventemerket: tri linor som lyser opp etter kvarandre, so ein ser
  // med ein gong at uppslaget er i gang.
  var VENTAR = '<div class="ventar" aria-busy="true">' +
    "<span></span><span></span><span></span></div>";

  // ---- Flisene -------------------------------------------------------
  // Uppslaget i rifta er eit samandrag. Det fulle ligg i flisene: kvar
  // modul er eit blad papir paa skrivebordet, til høgre for arket naar
  // det er plass til ei spalta, elles i gapet under samandraget. Lesaren
  // vel kva modular som er opne, og valet vert hugsa til neste ord.
  var MODULAR = [
    ["ordbok", "Ordbøker"], ["uttale", "Uttale"], ["upphav", "Opphav"],
    ["boygning", "Bøygning"], ["sitat", "Sitat"]
  ];
  var FRAA_SOGA = { upphav: true, boygning: true, sitat: true };
  var LAGER = "opne-modular";
  var MAALLAGER = "bøygningsmaal"; // maalet lesaren sist saag paa
  var u = null;       // uppslaget som er ope
  var innhald = null; // det kortet ligg i
  var tal = 0;        // kvart uppslag fær eit nummer; gamle svar vert kasta

  // Vali til lesaren. Utvidingi hev sitt eige lager (gap.js).
  function hugsa(namn) {
    if (u && u.vert.store) return u.vert.store.get(namn);
    try { return localStorage.getItem(namn); } catch (e) { return null; }
  }
  function lagra(namn, verd) {
    if (u && u.vert.store) { u.vert.store.set(namn, verd); return; }
    try { localStorage.setItem(namn, verd); } catch (e) {}
  }

  function opneModular() {
    try {
      var l = JSON.parse(hugsa(LAGER));
      if (Array.isArray(l)) return l;
    } catch (e) {}
    return ["upphav"];
  }
  function lagreModular(l) { lagra(LAGER, JSON.stringify(l)); }
  function smal() { return innerWidth < 600; }

  function reinKlassa(k) {
    return (k || "").replace(/[·,]/g, " ").replace(/\s+/g, " ").trim();
  }

  // klassedel vel den delen av ei flis som høver til fana som er open:
  // fyrst heile klassa, so berre ordklassa. Bøygningi stend berre under
  // si eigi ordklassa: «meg» er ikkje ei form av «mige» naar fana segjer
  // pronomen. Upphavet like eins, men eit utan ordklassa gjeld for alle.
  function klassedel(rot, namn) {
    var delar = Array.from(rot.querySelectorAll(".klassedel"));
    if (!u.klassa) return delar[0] || null;
    return namn === "boygning" ? medFormer(delar, u.klassa, "klassa")
      : medUpphav(delar, u.klassa, "klassa");
  }

  function medUpphav(liste, klassa, felt) {
    return likast(liste, klassa, felt) ||
      liste.find(function (e) { return !e.dataset[felt]; }) || null;
  }

  // medFormer er likast for bøygningi. Sume ordbøker kallar «min» eit
  // pronomen, men mi, mitt og mine stend hjaa deim som segjer
  // determinativ; daa laaner pronomenet derifraa.
  function medFormer(liste, klassa, felt) {
    return likast(liste, klassa, felt) ||
      (ordklassa(klassa) === "pronomen"
        ? likast(liste, "determinativ", felt) : null);
  }

  // malFor er modulen, um han hev noko for ordklassa paa fana.
  function malFor(namn) {
    var mm = u.maler[namn];
    var delt = namn === "boygning" || namn === "upphav";
    return mm && (!delt || klassedel(mal(namn), namn)) ? mm : null;
  }

  function mal(namn) {
    var t = document.createElement("template");
    t.innerHTML = u.maler[namn].html;
    return t.content;
  }

  // likast finn det elementet i lista som høver til ordklassa, etter
  // same regelen som klassedel.
  function likast(liste, klassa, felt) {
    var k = reinKlassa(klassa), ord = k.split(" ")[0], val = null;
    [function (x) { return x === k; },
      function (x) { return x.split(" ")[0] === ord; }
    ].forEach(function (lik) {
      if (!val) val = liste.find(function (e) {
        return lik(reinKlassa(e.dataset[felt]));
      }) || null;
    });
    return val;
  }

  // fyllPlator set inn det soga segjer: endingane attmed ordet og eitt
  // steg attende, i kvar plata for seg.
  function fyllPlator() {
    if (!innhald || !u.soga) return;
    innhald.querySelectorAll(".ordet").forEach(function (p) {
      var k = p.dataset.klassa;
      var ord = p.querySelector(".o").textContent.trim();
      var s = medUpphav(u.soga.steg, k, "steg");
      var t = endingarFor(ord, k);
      // «meg» treng ikkje standa attmed «meg».
      if (t !== null) p.querySelector(".endingar").textContent =
        t === ord ? "" : t;
      if (s) p.querySelector(".steg").replaceChildren(
        s.content.cloneNode(true));
    });
  }

  // endingarFor er bøygningi attmed ordet i yverskrifti, etter regelen i
  // SPEC.md: endingane gjeld berre ordet dei er laga av, so ei rad med det
  // ordet fremst vinn. Hev ingi rad det («snig», men «snik» paa norsk),
  // stend formene heile.
  function endingarFor(ord, klassa) {
    var eigne = u.soga.endingar.filter(function (e) {
      return e.dataset.base.toLowerCase() === ord.toLowerCase();
    });
    var e = medFormer(eigne, klassa, "endingar");
    if (e) return e.content.textContent.trim();
    e = medFormer(u.soga.endingar, klassa, "endingar");
    return e && e.dataset.whole;
  }

  // ordnaFaner syner so mange faner som fær plass, og set resten bak «+2».
  // Den valde fana er alltid framme.
  function ordnaFaner() {
    if (!innhald) return;
    innhald.querySelectorAll(".faner").forEach(function (f) {
      var knapp = f.querySelector(".fleire");
      if (!knapp) return;
      var resten = f.querySelector(".resten");
      Array.from(resten.children).forEach(function (b) {
        f.insertBefore(b, knapp);
      });
      lukkFaner(f);
      knapp.hidden = true;
      f.classList.remove("trong");
      var alle = Array.from(f.querySelectorAll("[data-fane]"));
      alle.sort(function (a, b) { return a.dataset.fane - b.dataset.fane; });
      alle.forEach(function (b) { f.insertBefore(b, knapp); });
      while (f.scrollWidth > f.clientWidth + 1) {
        var sist = alle.filter(function (b) {
          return b.parentNode === f &&
            b.getAttribute("aria-current") !== "true";
        }).pop();
        if (!sist) { // berre den valde att: ho lyt krympa
          f.classList.add("trong");
          break;
        }
        resten.insertBefore(sist, resten.firstChild);
        knapp.hidden = false;
        var n = resten.children.length;
        knapp.textContent = "+" + n;
        knapp.setAttribute("aria-label", n === 1
          ? "éi ordklassa til" : n + " ordklassor til");
      }
    });
  }

  function lukkFaner(f) {
    f.querySelector(".resten").hidden = true;
    f.querySelector(".fleire").setAttribute("aria-expanded", "false");
  }

  function vekslFaner(knapp) {
    var f = knapp.closest(".faner"), resten = f.querySelector(".resten");
    if (!resten.hidden) return lukkFaner(f);
    resten.hidden = false;
    knapp.setAttribute("aria-expanded", "true");
  }

  function byteFane(nr) {
    var p = innhald.querySelectorAll(".ordet");
    p.forEach(function (o, i) { o.toggleAttribute("data-gøymd", i !== nr); });
    u.klassa = p[nr].dataset.klassa;
    u.valdFane = true;
    innhald.querySelectorAll(".faner").forEach(function (f) {
      if (f.querySelector(".fleire")) lukkFaner(f);
    });
    var f = p[nr].querySelector('[data-fane="' + nr + '"]');
    if (f) f.focus({ preventScroll: true });
    teiknRad(); // sitati er talde for kvar klassa
    leggFliser();
  }

  // teiknRad: ein knapp per modul. Ein modul som er paa veg, stend
  // grautt; ein som ikkje fanst for dette ordet, fell burt.
  function teiknRad() {
    var rad = innhald && innhald.querySelector(".modular");
    if (!rad) return;
    var opne = synte(), h = "";
    MODULAR.forEach(function (m) {
      var namn = m[0], mm = malFor(namn);
      var ferdig = FRAA_SOGA[namn] ? u.sogaFerdig : u.ordFerdig;
      if (namn === "sitat" && u.sitatVentar) ferdig = false;
      // Uttalen finst berre for norrønt, so ingen ventar paa han.
      if (!mm && (ferdig || namn === "uttale")) return;
      var n = mm && mm.tal;
      if (n && namn === "sitat") n = quotesFor(mal(namn)).length;
      h += '<button type="button" data-modul="' + namn + '"' +
        (mm ? ' aria-pressed="' + (opne.indexOf(namn) >= 0) + '"'
          : " disabled") + ">" + m[1] +
        (n ? ' <span class="tal">' + esc(String(n)) + "</span>"
          : "") + "</button>";
    });
    rad.innerHTML = h;
  }

  function nyFlis(namn) {
    // Den valde bokstaven og hakane skal standa naar resten kjem.
    if (namn === "uttale" && u.uttaleflis) return u.uttaleflis;
    var f = document.createElement("section");
    f.className = "flis papir";
    f.dataset.modul = namn;
    f.dataset.blokk = u.vert.block || ""; // til kort (pronounce.js)
    f.appendChild(mal(namn));
    var val = klassedel(f, namn);
    f.querySelectorAll(".klassedel").forEach(function (d) {
      if (d !== val) d.remove();
    });
    if (namn === "uttale") u.uttaleflis = f;
    if (namn === "ordbok") silOrdbok(f);
    if (namn === "boygning" && val) visMaal(f, sistMaal(f));
    if (namn === "sitat") steps(f);
    f.querySelectorAll(".whole-table").forEach(function (d) {
      // Flisene vert teikna att naar vindauga skifter storleik.
      d.open = !!u.whole;
      d.addEventListener("toggle", function () { u.whole = d.open; });
    });
    return f;
  }

  function ordklassa(k) { return reinKlassa(k).split(" ")[0]; }

  // silOrdbok lèt berre ordklassa paa fana standa. Ei kjelda som ikkje
  // hev ordet i den klassa, gjeng ut; hev ingi det, stend alle.
  function silOrdbok(f) {
    var k = ordklassa(u.klassa);
    var alle = Array.from(f.querySelectorAll(".uppslag"));
    var ikkje = alle.filter(function (o) {
      return ordklassa(o.dataset.klassa) !== k;
    });
    if (ikkje.length === alle.length) return;
    ikkje.forEach(function (o) {
      var s = o.closest(".kjelda");
      o.remove();
      if (!s.querySelector(".uppslag, .lina")) s.remove();
    });
  }

  // maallager: valet gjeld for bøker med same maalet fremst, so «nynorsk»
  // valt i ei norsk bok ikkje gøymer dansken i ei dansk.
  function maallager(f) {
    var p = f.querySelector("[data-maal]");
    return MAALLAGER + (p && p.dataset.maal === "dansk" ? ":dansk" : "");
  }

  function sistMaal(f) { return hugsa(maallager(f)) || ""; }

  // visMaal syner bøygningi i eitt maal, og dei andre som val under.
  function visMaal(f, maal) {
    var alle = Array.from(f.querySelectorAll("[data-maal]"));
    var no = alle.find(function (p) { return p.dataset.maal === maal; }) ||
      alle[0];
    if (!no) return;
    alle.forEach(function (p) { p.hidden = p !== no; });
    f.querySelector(".maalnamn").textContent = "– " + no.dataset.maal;
    f.querySelector(".maalval").innerHTML = alle.length < 2 ? "" :
      alle.map(function (p) {
        return '<button type="button" class="i-tekst" data-maalval="' +
          esc(p.dataset.maal) + '" aria-current="' + (p === no) + '">' +
          esc(p.dataset.maal) + "</button>";
      }).join("");
  }

  // quotesFor er sitati til ordklassa paa fana. Hev ho ingi, stend alle.
  function quotesFor(rot) {
    var alle = Array.from(rot.querySelectorAll(".sitata figure"));
    var k = ordklassa(u.klassa);
    var med = alle.filter(function (s) {
      var x = ordklassa(s.dataset.klassa);
      return !x || x === k;
    });
    return med.length ? med : alle;
  }

  // steps: eit sitat um gongen, og ‹ 2 / 5 › under. Sitati ligg oppaa
  // kvarandre, so knappane stend i ro naar ein blar.
  function steps(f) {
    var med = quotesFor(f), rad = f.querySelector(".quote-steps");
    f.querySelectorAll(".sitata figure").forEach(function (s) {
      if (med.indexOf(s) < 0) s.remove();
    });
    if (med.length < 2) { rad.remove(); return; }
    // Det lesaren hev bladt til, stend naar fleire sitat kjem.
    showQuote(f, Math.max(0, med.findIndex(function (s) {
      return s.textContent === u.sitat;
    })));
    rad.addEventListener("click", function (e) {
      var b = e.target.closest("[data-step]");
      if (b) stepQuote(f, +b.dataset.step);
    });
    var fraa = null;
    f.addEventListener("touchstart", function (e) {
      var t = e.touches[0];
      fraa = e.touches.length === 1 ? [t.clientX, t.clientY] : null;
    }, { passive: true });
    f.addEventListener("touchend", function (e) {
      if (!fraa || !getSelection().isCollapsed) return;
      var t = e.changedTouches[0];
      var x = t.clientX - fraa[0], y = t.clientY - fraa[1];
      fraa = null;
      if (Math.abs(x) > 40 && Math.abs(x) > 2 * Math.abs(y)) {
        stepQuote(f, x < 0 ? 1 : -1);
      }
    });
  }

  function showQuote(f, nr) {
    var alle = f.querySelectorAll(".sitata figure");
    var rad = f.querySelector(".quote-steps");
    alle.forEach(function (s, i) {
      s.toggleAttribute("data-gøymd", i !== nr);
    });
    rad.querySelector("span").textContent = nr + 1 + " / " + alle.length;
    // aria-disabled: ein avslegen knapp misser fokus, og pilene med.
    rad.querySelectorAll("button").forEach(function (b) {
      b.setAttribute("aria-disabled",
        !alle[nr + +b.dataset.step]);
    });
  }

  function stepQuote(f, d) {
    var alle = Array.from(f.querySelectorAll(".sitata figure"));
    var nr = d + alle.findIndex(function (s) {
      return !s.hasAttribute("data-gøymd");
    });
    if (!alle[nr]) return;
    u.sitat = alle[nr].textContent;
    showQuote(f, nr);
  }

  // Pilene blar medan skuffa er open og ingen annan stad hev fokus.
  document.addEventListener("keydown", function (e) {
    var d = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
    var rad = d && u && document.querySelector(".flis .quote-steps");
    if (!rad || e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return;
    var a = document.activeElement;
    if (a && a !== document.body &&
      (!a.closest(".rift, .fliser") ||
        a.matches("input, textarea, select"))) return;
    e.preventDefault();
    stepQuote(rad.closest(".flis"), d);
  });

  // synte: dei valde flisene som finst for ordet og fær plass. Paa ein
  // smal skjerm er det dei tvo siste.
  function synte() {
    var l = opneModular().filter(malFor);
    return smal() ? l.slice(-2) : l;
  }

  // leggFliser legg dei opne flisene i gapet, eller paa bordet attmed naar
  // sida hev eit (desk i bibliotek.js).
  function leggFliser() {
    if (!u || !innhald || u.vert.there && !u.vert.there()) return;
    var gap = innhald.querySelector(".fliser.i-gapet");
    var opne = synte();
    var namn = MODULAR.map(function (m) { return m[0]; })
      .filter(function (n) { return opne.indexOf(n) >= 0; });
    gap.innerHTML = "";
    var spalta = u.vert.desk && u.vert.desk(namn.length,
      smal() ? 0 : opneModular().length, paaKlikk) || [gap, gap];
    // Ordbøkene er lange, og fær den fyrste spalta aaleine.
    var bok = namn[0] === "ordbok";
    namn.forEach(function (n, i) {
      spalta[bok ? +(i > 0) : i % 2].appendChild(nyFlis(n));
    });
  }

  function veksle(namn) {
    // Ei flis som er vald, men ikkje fekk plass, gjeng ut or valet; elles
    // vilde ho dukka upp naar ein let att ei onnor.
    var syner = synte(), l = opneModular().filter(function (n) {
      return n !== namn && (!malFor(n) || syner.indexOf(n) >= 0);
    });
    if (syner.indexOf(namn) < 0) l.push(namn);
    lagreModular(l);
    teiknRad();
    leggFliser();
  }

  function paaKlikk(e) {
    var b = e.target.closest("button");
    if (!b || !u) return;
    if (b.dataset.modul) veksle(b.dataset.modul);
    else if (b.dataset.fane) byteFane(+b.dataset.fane);
    else if (b.classList.contains("fleire")) vekslFaner(b);
    else if (b.dataset.maalval) {
      lagra(maallager(b.closest(".flis")), b.dataset.maalval);
      visMaal(b.closest(".flis"), b.dataset.maalval);
    } else if (u.vert.press) u.vert.press(b);
  }

  // kannByta: eit betre svar fær byta ut det fyrste med ein gong lappen er
  // komen, men ikkje ei tyding nokon les. Er tydingi den same, er det
  // berre fanene som er nye.
  var LES = 1200; // ms
  function kannByta(pl) {
    var tekst = function (rot) {
      return rot.querySelector(".plata").textContent
        .replace(/\s+/g, " ").trim();
    };
    var no = tekst(innhald.querySelector(".plator"));
    return !u.valdFane && (no === "–" || no === tekst(pl) ||
      performance.now() - u.synt < LES);
  }

  // hentResten: /ord svara fyrr alle ordbøkene hadde svara, og med shown
  // ventar han paa den neste umgangen (lookup_now.go).
  function hentResten(shown, nummer) {
    u.vert.word(shown).then(function (html) {
      mottak(html, nummer, false, false, true);
    }).catch(function () {});
  }

  function mottak(html, nummer, fraaSoga, fraaUttale, rest) {
    if (nummer !== tal || !u) return;
    var t = document.createElement("template");
    t.innerHTML = html;
    var pl = t.content.querySelector(".plator");
    if (pl && (!rest || kannByta(pl))) {
      innhald.querySelector(".plator").replaceWith(pl);
      u.klassa = pl.firstElementChild.dataset.klassa || "";
    }
    if (fraaSoga) u.soga = {
      steg: Array.from(t.content.querySelectorAll("[data-steg]")),
      endingar: Array.from(t.content.querySelectorAll("[data-endingar]"))
    };
    t.content.querySelectorAll("template[data-modul]").forEach(function (m) {
      u.maler[m.dataset.modul] = { html: m.innerHTML,
        tal: m.dataset.tal || "" };
    });
    if (fraaSoga) {
      u.sogaFerdig = true;
      u.sitatVentar = !!t.content.querySelector("[data-pending]");
    } else if (!fraaUttale) {
      u.ordFerdig = true;
      if (!rest) u.synt = performance.now();
      var m = t.content.querySelector("[data-shown]");
      if (m) hentResten(m.dataset.shown, nummer);
    }
    fyllPlator();
    ordnaFaner();
    teiknRad();
    leggFliser();
  }

  var gjenteikn = 0;
  addEventListener("resize", function () {
    clearTimeout(gjenteikn);
    gjenteikn = setTimeout(function () {
      ordnaFaner();
      leggFliser();
    }, 120);
  });

  function start(word, buttons) {
    return '<div class="plator"><div class="ordet"><div class="hode">' +
      '<span class="o">' + esc(word) + "</span></div>" + VENTAR +
      "</div></div>" +
      '<div class="modulrad"><span class="modular"></span>' +
      '<span class="skil"></span>' + (buttons || "") + "</div>" +
      '<div class="fliser i-gapet"></div>';
  }

  // open spyr um svaret og fyller kortet i box.
  function open(box, host) {
    var nummer = ++tal;
    innhald = box;
    u = { maler: {}, klassa: "", soga: null, ordFerdig: false,
      sogaFerdig: false, vert: host };
    innhald.addEventListener("click", paaKlikk);
    teiknRad();
    leggFliser();
    if (host.sound) {
      host.sound().then(function (html) {
        mottak(html, nummer, false, true);
      }).catch(function () {});
    }
    host.word(0).then(function (html) {
      mottak(html, nummer, false);
    }).catch(function (e) {
      if (nummer !== tal || !u) return;
      innhald.querySelector(".ventar").outerHTML = '<p class="feil">' +
        esc(e.words || "–") + "</p>";
      u.ordFerdig = true;
      teiknRad();
    });
    // Wikiquote er treg: fyrst alt det andre, so sitati derifraa.
    var soga = function (sitat) {
      host.story(sitat).then(function (html) {
        mottak(html, nummer, true);
        if (!sitat && nummer === tal && u && u.sitatVentar) soga(true);
      }).catch(function () {
        if (nummer !== tal || !u) return;
        u.sogaFerdig = true;
        u.sitatVentar = false;
        teiknRad();
      });
    };
    soga(false);
  }

  // close: kortet er burte, og svar som er paa veg, vert kasta.
  function close() {
    tal++;
    u = null;
    innhald = null;
  }

  window.RiftCard = { start: start, open: open, close: close,
    esc: esc, waiting: VENTAR };
})();
