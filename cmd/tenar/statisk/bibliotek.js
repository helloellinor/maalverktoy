// Trykk paa eit ord: uppslag. Trykk paa eit namn: rollekort. Fraa
// uppslaget: eit kort av ordet eller av replikken.
//
// Gjeld i Grammatikken (.bolk) og i dei andre bøkene (.stykkeark). Der
// er ei forkorting òg eit ord (abbreviations.js). Svaret opnar
// seg i ei rift under lina (rift.js). Ordet som er trykt, vert merkt gult
// medan rifta er open, med CSS Custom Highlight naar nettlesaren kann det.
(function () {
  "use strict";

  var grunnMerke = document.querySelector('meta[name="grunn"]');
  var GRUNN = grunnMerke ? grunnMerke.content : "";
  function veg(sti) { return GRUNN + sti; }

  var stykke = document.querySelector(".stykkeark");
  var BOK = stykke ? stykke.dataset.bok : "grammatik";

  // ---- Rifta --------------------------------------------------------
  var innhald = null; // innhaldet i rifta som er open no
  var merkt = null; // knappen som er merkt medan rifta er open
  var tal = 0; // kvart uppslag fær eit nummer; gamle svar vert kasta

  function rydd() {
    innhald = null;
    u = null;
    if (bord) { bord.remove(); bord = null; }
    // Arket vert liggjande der det ligg: neste ordet skal ikkje flytta
    // det att og fram.
    tal++;
    if (window.CSS && CSS.highlights) CSS.highlights.delete("trykt");
    if (merkt) { merkt.classList.remove("trykt"); merkt = null; }
  }

  // opna gjev rifta, eller null naar ingen stad finst aa opne henne.
  function opna(anker, html) {
    var r = window.Rift && Rift.opne(anker, function (inn) {
      inn.innerHTML = html;
    }, { eigar: "ord", vedLukk: rydd });
    if (!r) return null;
    innhald = r.innhald;
    innhald.setAttribute("role", "dialog");
    return r;
  }

  // blad legg eit stykke av papiret i boki i rifta og gjev det attende.
  // Ei note og eit rollekort ligg paa det, som eit uppslag paa kortet sitt.
  function blad(html) {
    var b = document.createElement("div");
    b.className = "papir rift-leaf";
    b.innerHTML = html;
    innhald.appendChild(b);
    return b;
  }

  function ope() { return !!innhald && Rift.eigar() === "ord"; }
  function latAtt() { if (ope()) Rift.lukk(); }

  function esc(s) {
    return s.replace(/[&<>"]/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c];
    });
  }

  // Svar som alt er henta i denne sida, og dei som er paa veg. Same
  // ordet andre gongen kjem utan nettrunde; eit ord som er paa veg
  // fraa pointerdown, vert ikkje spurt um att ved klikket.
  var henta = new Map();

  function tekstAv(adr) {
    if (henta.has(adr)) return henta.get(adr);
    var p = fetch(adr).then(function (r) {
      if (window.Fraakopla) Fraakopla.utlogga(r);
      if (!r.ok) throw new Error(r.status);
      // Ei ordbok vantar: neste trykk skal spyrja att.
      if (r.headers.get("X-Late")) {
        setTimeout(function () { henta.delete(adr); }, 5000);
      }
      return r.text();
    });
    henta.set(adr, p);
    p.catch(function () { henta.delete(adr); });
    return p;
  }

  function hent(adr, maal, nr) {
    tekstAv(adr).then(function (html) {
      if (nr === tal) maal.innerHTML = html;
    }).catch(function () {
      if (nr === tal) maal.innerHTML = '<p class="feil">–</p>';
    });
  }

  // Ventemerket: tri linor som lyser opp etter kvarandre, so ein ser
  // med ein gong at uppslaget er i gang.
  var VENTAR = '<div class="ventar" aria-busy="true">' +
    "<span></span><span></span><span></span></div>";

  // stad er kvar i boki ordet stend (ordstad); han segjer tenaren kva
  // setning han skal lesa.
  function ordAdr(ord, maal, stad, bok) {
    return veg("/ord?ord=" + encodeURIComponent(ord) + "&bok=" +
      encodeURIComponent(bok) + (maal ? "&maal=" + maal : "") + stad);
  }

  // bokVed er boki flata høyrer til. Umsetjingi i den andre spalta er ei
  // onnor bok enn sida (saman.js).
  function bokVed(flate) {
    var s = flate.closest(".other");
    return s ? s.dataset.book : BOK;
  }

  // maalVed gjev maalet der flata stend, naar det er eit anna enn boki er
  // paa: ei sida av eit strofepar, eller eit heilt kapittel.
  function maalVed(flate) {
    if (flate.closest(".other")) return "";
    var s = flate.closest(".strofepar .side, main[data-lang]");
    return s ? s.lang : "";
  }

  // ---- Ordet under fingeren -----------------------------------------
  var BOKSTAV = /[\p{L}\p{M}ſ]/u;

  function caret(x, y) {
    if (document.caretPositionFromPoint) {
      var p = document.caretPositionFromPoint(x, y);
      return p && { node: p.offsetNode, off: p.offset };
    }
    if (document.caretRangeFromPoint) {
      var r = document.caretRangeFromPoint(x, y);
      return r && { node: r.startContainer, off: r.startOffset };
    }
    return null;
  }

  // beside er teksten paa hi sida av eit delingsmerke (.hyphen), der
  // same ordet gjeng vidare. way er "previousSibling" eller "nextSibling".
  function beside(node, way) {
    var mark = node[way], next = mark && mark[way];
    return next && mark.className === "hyphen" && next.nodeType === 3
      ? next : null;
  }

  function ordVed(x, y) {
    // Delestreken er ikkje tekst, so der svarar Safari med byrjingi av
    // sida. Ordet er det streken stend etter.
    var strek = document.elementFromPoint(x, y);
    strek = strek && strek.className === "hyphen" && strek.previousSibling;
    var c = strek ? { node: strek, off: strek.length } : caret(x, y);
    if (!c || !c.node || c.node.nodeType !== 3) return null;
    var nodes = [c.node], n = c.node, a = c.off;
    while ((n = beside(n, "previousSibling"))) {
      nodes.unshift(n);
      a += n.length;
    }
    for (n = c.node; (n = beside(n, "nextSibling"));) nodes.push(n);
    var t = nodes.map(function (e) { return e.data; }).join(""), b = a;
    var bindestrek = function (i) {
      return (t[i] === "-" || t[i] === "’" || t[i] === "'") &&
        BOKSTAV.test(t[i - 1] || "") && BOKSTAV.test(t[i + 1] || "");
    };
    while (a > 0 && (BOKSTAV.test(t[a - 1]) || bindestrek(a - 1))) a--;
    while (b < t.length && (BOKSTAV.test(t[b]) || bindestrek(b))) b++;
    if (a === b) return null;
    var range = document.createRange();
    var at = 0;
    nodes.forEach(function (e) {
      var end = at + e.length;
      if (a >= at && a < end) range.setStart(e, a - at);
      if (b > at && b <= end) range.setEnd(e, b - at);
      at = end;
    });
    // Caret-API-et gjev næraste ord sjølv i margen; fingeren skal
    // vera paa ordet.
    var rr = range.getBoundingClientRect();
    if (!strek && (x < rr.left - 4 || x > rr.right + 4 ||
        y < rr.top - 4 || y > rr.bottom + 4)) return null;
    return { ord: t.slice(a, b), range: range };
  }

  // under er det som stend under fingeren: eit ord, eller ei forkorting
  // boki forklaarar sjølv, med forklaaringi i full.
  function under(flate, x, y) {
    var funne = ordVed(x, y);
    return funne && !stykke && window.Abbreviations &&
      Abbreviations.at(flate, funne.range) || funne;
  }

  // wordAt er ordet under musa, for menyen i highlights.js.
  window.wordAt = function (e) {
    var flate = tekstflate(e.target);
    var funne = flate && under(flate, e.clientX, e.clientY);
    return funne ? funne.range : null;
  };

  // ordstad er staden til ordet: blokki, og kor mange gonger same forma
  // kjem fyrr i henne. Teksten sjølv vert aldri send.
  var ORD = /[\p{L}ſ]+(?:[-'’][\p{L}ſ]+)*/gu; // som reOrd i kort.go
  function ordstad(flate, funne) {
    var fyre = document.createRange(), n = 0;
    var tel = function (t) {
      (t.match(ORD) || []).forEach(function (o) { if (o === funne.ord) n++; });
    };
    // Ei ruta i ein tabell segjer sjølv kva blokk ho høyrer til.
    var rot = flate.closest(".strofepar .side") || flate.dataset.b &&
      flate.closest(".tabell, figure") || flate.closest(".oppsett") || flate;
    var p = rot === flate ? [flate]
      : Array.from(rot.querySelectorAll("p, caption, td, th, figcaption"));
    p.slice(0, Math.max(0, p.indexOf(flate))).forEach(function (e) {
      tel(e.textContent);
    });
    fyre.setStart(flate, 0);
    fyre.setEnd(funne.range.startContainer, funne.range.startOffset);
    tel(fyre.toString());
    return "&block=" + encodeURIComponent(blokkAv(flate)) + "&nth=" + n;
  }

  // setningAv gjev setningi ordet stend i, i grammatikken.
  function setningAv(blokk, range) {
    var fyre = document.createRange();
    fyre.setStart(blokk, 0);
    fyre.setEnd(range.startContainer, range.startOffset);
    var heil = blokk.textContent.replace(/\s+/g, " ");
    var pos = fyre.toString().replace(/\s+/g, " ").length;
    var start = 0, slutt = heil.length;
    var re = /[.!?;:]\s/g, m;
    while ((m = re.exec(heil))) {
      if (m.index < pos) start = m.index + 2;
      else { slutt = m.index + 1; break; }
    }
    var s = heil.slice(start, slutt).trim();
    if (s.length > 320) s = s.slice(Math.max(0, pos - start - 150))
      .slice(0, 300).trim();
    return s;
  }

  function radtekst(td) {
    return Array.from(td.parentNode.cells, function (c) {
      return c.textContent.replace(/\s+/g, " ").trim();
    }).filter(Boolean).join(" · ");
  }

  // strofaAv gjev heile strofa ei versline stend i, med skraastrek
  // millom linone. Éi line aaleine er sjeldan ei meining.
  function strofaAv(lina) {
    var side = lina.closest(".strofepar .side"), liner;
    if (side) {
      liner = Array.prototype.slice.call(side.querySelectorAll(".vers"));
    } else {
      var a = lina;
      var fyrre = function (e) {
        var p = e.previousElementSibling;
        return !e.matches(".strofe") && p && p.matches(".vers") ? p : null;
      };
      while (fyrre(a)) a = fyrre(a);
      for (liner = [a]; (a = a.nextElementSibling) &&
        a.matches(".vers:not(.strofe)");) liner.push(a);
    }
    return liner.map(function (l) {
      return l.textContent.replace(/\s+/g, " ").trim();
    }).filter(function (t) { return !/^\d*\.?$/.test(t); }).join(" / ");
  }

  // ---- Kort ---------------------------------------------------------
  function lagKort(knapp, data, range) {
    var skjema = new URLSearchParams(data);
    knapp.disabled = true;
    fetch(veg("/kort"), { method: "POST", body: skjema })
      .then(function (r) {
        if (!r.ok) throw new Error(r.status);
        return r.json();
      }).then(function (j) {
        knapp.classList.add("lagra");
        knapp.textContent = "✓ " + knapp.textContent;
        tellKort(data, range);
        var f = document.querySelector(".kortlenkje .forfalne");
        if (j.forfalne && !f) {
          var l = document.querySelector(".kortlenkje");
          if (l) {
            f = document.createElement("span");
            f.className = "forfalne";
            l.appendChild(document.createTextNode(" "));
            l.appendChild(f);
          }
        }
        if (f) f.textContent = j.forfalne;
      }).catch(function (e) {
        if (!(e instanceof TypeError)) { knapp.disabled = false; return; }
        kortUtanNett(data).then(function () {
          knapp.classList.add("lagra");
          knapp.textContent = "✓ " + knapp.textContent;
          tellKort(data, range);
        }).catch(function () { knapp.disabled = false; });
      });
  }

  // tellKort segjer fraa til merki (highlights.js) at det er laga kort av
  // range, so det vert streka i teksti òg.
  function tellKort(d, range) {
    document.dispatchEvent(new CustomEvent("card", { detail: { range: range,
      card: d.slag === "ord" &&
        "word:" + d.bok + ":" + d.ord.toLowerCase() } }));
  }

  // kortUtanNett legg kortet i utboksen (fraakopla.js), slik tenaren
  // sjølv hadde laga det.
  function kortUtanNett(d) {
    var h = { type: "card.add", book: d.bok, part: "a" + (d.del + 1),
      block: d.blokk };
    var svar;
    if (d.slag === "ord") {
      svar = d.ord.toLowerCase();
      h.kind = "word";
      h.form = d.ord;
      h.card = "word:" + d.bok + ":" + svar;
    } else {
      // Namnet stend paa rollekortet, som er med naar boki er det.
      h.kind = "line";
      h.card = "line:" + d.bok + ":" + d.blokk;
      svar = tekstAv(rolleAdr(d.rolle)).then(function (html) {
        return new DOMParser().parseFromString(html, "text/html")
          .querySelector(".flak-ord").textContent;
      });
    }
    return Promise.resolve(svar).then(function (s) {
      h.answer = s;
      h.text = d.tekst;
      Fraakopla.hending(h);
    });
  }

  function rolleAdr(rolle) {
    return veg("/rolle/" + BOK + "/" + encodeURIComponent(rolle));
  }

  // replikktekst er replikken utan sceneanvisningane, og med skraastrek
  // millom verslinone, som tenaren skriv honom.
  function replikktekst(tale) {
    var liner = Array.from(tale.querySelectorAll("p:not(.anvisning)"));
    var vers = liner.some(function (p) { return p.matches(".vers"); });
    return liner.map(function (p) {
      p = p.cloneNode(true);
      p.querySelectorAll(".anv").forEach(function (a) { a.remove(); });
      return p.textContent.replace(/\s+/g, " ").trim();
    }).filter(Boolean).join(vers ? " / " : " ");
  }

  // ---- Trykk --------------------------------------------------------
  function tekstflate(el) {
    if (el.closest(".rift")) return null;
    if (stykke) return el.closest(".stykkeark .tekst");
    var p = el.closest(".bolk p, .bolk td");
    return p && !p.closest(".colophon") ? p : null;
  }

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
  var BORDLUFT = 32;  // luft mellom arket og flisene
  var FLIS = 300;     // breiddi aat ei flis; ho er den same yveralt
  var TVO = 2 * FLIS + 16; // tvo spaltor med flisar
  var MAALLAGER = "bøygningsmaal"; // maalet lesaren sist saag paa
  var u = null;       // uppslaget som er ope
  var bord = null;    // spalta paa skrivebordet, naar ho finst

  function opneModular() {
    try {
      var l = JSON.parse(localStorage.getItem(LAGER));
      if (Array.isArray(l)) return l;
    } catch (e) {}
    return ["upphav"];
  }
  function lagreModular(l) {
    try { localStorage.setItem(LAGER, JSON.stringify(l)); } catch (e) {}
  }
  function smal() { return innerWidth < 600; }

  function sogaAdr(ord, maal, sitat, bok) {
    return veg("/soga?ord=" + encodeURIComponent(ord) + "&bok=" +
      encodeURIComponent(bok) + (maal ? "&maal=" + maal : "") +
      (sitat ? "&quotes=1" : ""));
  }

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
    f.dataset.blokk = u.data.blokk || ""; // til kort (pronounce.js)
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

  function sistMaal(f) {
    try { return localStorage.getItem(maallager(f)) || ""; }
    catch (e) { return ""; }
  }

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

  // leggFliser legg dei opne flisene paa bordet eller i gapet.
  // flyttArk gjev plass til flisene attmed arket, eller legg arket
  // attende midt paa bordet. Oppsettet vert rett med ein gong; det ein
  // ser, er ein transform som glid fraa den gamle staden, so
  // nettlesaren teiknar arket éin gong og berre skyv det. treng er
  // breiddi flisene helst vil ha. Gjev rommet til høgre for arket.
  var GLID = 260, gliande = [];
  function flyttArk(vil, treng) {
    var alle = Array.prototype.slice.call(document.querySelectorAll(
      ".volume"));
    var fyrr = alle.map(function (e) { return e.getBoundingClientRect(); });
    // Svari kjem i tvo umgangar. Er arket alt paa veg naar den andre
    // kjem, maaler me der det skal enda, og let det so glida vidare.
    var tid = gliande.map(function (a) { return a.currentTime; });
    gliande.forEach(function (a) { a.finish(); });
    var rot = document.documentElement;
    var ark = document.querySelector(".volume");
    if (!ark) return 0;
    var rom = function () {
      return rot.clientWidth - ark.getBoundingClientRect().right -
        BORDLUFT - 24;
    };
    var hadde = rot.classList.contains("med-fliser");
    rot.classList.remove("med-fliser");
    // Er det rom nok der arket ligg, rører me det ikkje.
    if (vil && rom() < treng) {
      rot.classList.add("med-fliser");
      if (rom() < FLIS) rot.classList.remove("med-fliser");
    }
    var plass = rom();
    if (rot.classList.contains("med-fliser") === hadde) {
      gliande.forEach(function (a, i) {
        if (tid[i] === null || tid[i] >= GLID) return;
        a.currentTime = tid[i];
        a.play();
      });
      return plass;
    }
    gliande = [];
    if (!matchMedia("(prefers-reduced-motion: reduce)").matches) {
      alle.forEach(function (e, i) {
        var d = fyrr[i].left - e.getBoundingClientRect().left;
        var syner = fyrr[i].bottom > 0 && fyrr[i].top < innerHeight;
        if (!d || !syner) return;
        gliande.push(e.animate(
          [{ transform: "translateX(" + d + "px)" }, { transform: "none" }],
          { duration: GLID, easing: "cubic-bezier(0.32, 0, 0.24, 1)" }));
      });
    }
    return plass;
  }

  // synte: dei valde flisene som finst for ordet og fær plass. Paa ein
  // smal skjerm er det dei tvo siste.
  function synte() {
    var l = opneModular().filter(malFor);
    return smal() ? l.slice(-2) : l;
  }

  function leggFliser() {
    if (!u || !ope()) return;
    var gap = innhald.querySelector(".fliser.i-gapet");
    var rift = innhald.closest(".rift");
    var ark = rift && rift.closest(".ark-flate");
    var opne = synte();
    var namn = MODULAR.map(function (m) { return m[0]; })
      .filter(function (n) { return opne.indexOf(n) >= 0; });
    gap.innerHTML = "";
    var nytt = !bord;
    if (bord) { bord.remove(); bord = null; }
    // Er det ikkje plass til ei flis attmed arket, gjeng ho i gapet.
    // Berre valet til lesaren flytter arket; eit ord utan flisar gjer
    // det ikkje, for daa vilde arket fara att og fram.
    var valde = opneModular().length;
    var rom = flyttArk(!smal() && valde > 0, valde > 1 ? TVO : FLIS);
    var maal = gap;
    if (ark && rom >= FLIS && namn.length) {
      // Flisene byrjar øvst i vindauget, so mest mogeleg syner. Er dei
      // fyrst lagde, held dei høgdi. Høgrekanten er rekna or rommet, for
      // arket kann vera midt i glidingi.
      if (nytt) u.topp = Rift.rull() + 24 + Math.max(0, document
        .querySelector(".hylletopp").getBoundingClientRect().bottom);
      var hogre = document.documentElement.clientWidth - rom -
        BORDLUFT - 24;
      bord = document.createElement("div");
      bord.className = "fliser paa-bordet" + (nytt ? " nytt" : "");
      bord.style.left = (hogre + BORDLUFT + scrollX) + "px";
      bord.style.top = u.topp + "px";
      bord.addEventListener("click", paaKlikk);
      document.body.appendChild(bord);
      maal = bord;
    }
    // Ordbøkene er lange, og fær den fyrste spalta aaleine.
    var tvo = maal === bord && rom >= TVO && namn.length > 1;
    var spalta = tvo ? [0, 1].map(function () {
      var d = document.createElement("div");
      d.className = "slip-column";
      return bord.appendChild(d);
    }) : [maal, maal];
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

  // peek syner avsnittet paa det andre maalet i gapet (saman.js).
  function peek(knapp) {
    var nummer = tal;
    Saman.peek(u.data.blokk).then(function (p) {
      if (nummer !== tal || !innhald || !p) return;
      innhald.querySelector(".modulrad").after(p);
      knapp.remove();
      document.dispatchEvent(new Event("jump"));
      p.scrollIntoView({ block: "nearest" });
    }).catch(function () {});
  }

  function paaKlikk(e) {
    var b = e.target.closest("button");
    if (!b || !u) return;
    if ("peek" in b.dataset) peek(b);
    else if (b.dataset.modul) veksle(b.dataset.modul);
    else if (b.dataset.fane) byteFane(+b.dataset.fane);
    else if (b.classList.contains("fleire")) vekslFaner(b);
    else if (b.dataset.maalval) {
      try {
        localStorage.setItem(maallager(b.closest(".flis")),
          b.dataset.maalval);
      } catch (feil) {}
      visMaal(b.closest(".flis"), b.dataset.maalval);
    } else if (b.dataset.kort) {
      lagKort(b, Object.assign({}, u.data, { slag: b.dataset.kort }),
        b.dataset.kort === "ord" ? u.range : u.tale);
    }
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
    var adr = u.adr, neste = adr + "&shown=" + shown;
    tekstAv(neste).then(function (html) {
      henta.delete(neste);
      henta.set(adr, Promise.resolve(html));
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

  // blokkAv er den varige id-en til blokki ordet stend i.
  function blokkAv(flate) {
    var b = flate.closest("[data-b], [data-other]") ||
      flate.closest(".oppsett") || flate;
    return b.dataset.b || b.dataset.other || b.id;
  }

  function trykkOrd(e, flate, funne) {
    var nr = 0, del = 0, tekst;
    var replikk = flate.closest(".replikk");
    if (stykke) {
      del = parseInt(stykke.dataset.del || "0", 10);
      if (replikk) nr = parseInt(replikk.dataset.nr, 10);
      // Ein replikk er heil; i ei bok er setningi nok.
      tekst = replikk ? replikktekst(flate)
        : flate.matches(".bokark .vers") ? strofaAv(flate)
        : setningAv(flate, funne.range);
    } else {
      var bolk = flate.closest(".bolk");
      del = parseInt(bolk ? bolk.dataset.del : "0", 10);
      // Ei ruta i ei tavla segjer lite aaleine; rada gjer det.
      tekst = flate.matches("td") ? radtekst(flate)
        : setningAv(flate, funne.range);
    }
    var other = flate.closest(".other");
    if (other) del = other.dataset.page - 1;
    var ord = funne.ord, maal = maalVed(flate), bok = bokVed(flate);
    var stad = ordstad(flate, funne);
    var r = opna({ range: funne.range },
      '<div class="plator"><div class="ordet"><div class="hode">' +
      '<span class="o">' + esc(ord) + "</span></div>" + VENTAR +
      "</div></div>" +
      '<div class="modulrad"><span class="modular"></span>' +
      '<span class="skil"></span>' +
      '<button type="button" class="kortknapp" data-kort="ord">' +
      "Lag kort</button>" +
      (nr ? '<button type="button" class="kortknapp" ' +
        'data-kort="replikk">Kort av replikken</button>' : "") +
      (window.Saman && Saman.narrow() ? '<button type="button" ' +
        'class="kortknapp" data-peek>' + esc(Saman.name) + "</button>"
        : "") +
      "</div>" + '<div class="fliser i-gapet"></div>');
    if (!r) return;
    var nummer = ++tal;
    if (window.CSS && CSS.highlights && window.Highlight) {
      CSS.highlights.set("trykt", new Highlight(r.range || funne.range));
    }
    var tale = document.createRange();
    tale.selectNodeContents(flate);
    u = { maler: {}, klassa: "", soga: null, ordFerdig: false,
      sogaFerdig: false, range: funne.range, tale: tale,
      data: { bok: bok, del: del, nr: nr, ord: ord, tekst: tekst,
        blokk: blokkAv(flate), rolle: replikk &&
          replikk.querySelector(".talar").dataset.rolle } };
    innhald.addEventListener("click", paaKlikk);
    teiknRad();
    leggFliser();
    if (maal === "non") {
      tekstAv(veg("/sound/word?ord=" + encodeURIComponent(ord) +
        "&bok=" + encodeURIComponent(BOK)))
        .then(function (html) { mottak(html, nummer, false, true); })
        .catch(function () {});
    }
    u.adr = ordAdr(ord, maal, stad, bok);
    tekstAv(u.adr).then(function (html) {
      mottak(html, nummer, false);
    }).catch(function () {
      if (nummer !== tal || !u) return;
      innhald.querySelector(".ventar").outerHTML = '<p class="feil">–</p>';
      u.ordFerdig = true;
      teiknRad();
    });
    // Wikiquote er treg: fyrst alt det andre, so sitati derifraa.
    var soga = function (sitat) {
      tekstAv(sogaAdr(ord, maal, sitat, bok)).then(function (html) {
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

  // Ei forkorting opnar seg som eit ord. Svaret stend i boki sjølv, so
  // det kjem med ein gong.
  function trykkForkorting(e, flate, funne) {
    var r = opna({ range: funne.range },
      '<div class="plator"><div class="ordet"><div class="hode">' +
      '<span class="o">' + esc(funne.ord) + '</span></div>' +
      '<div class="midt"><div class="plata">' + esc(funne.full) +
      "<cite>Forklaring af nogle Forkortninger</cite></div></div>" +
      "</div></div>");
    if (!r) return;
    tal++;
    if (window.CSS && CSS.highlights && window.Highlight) {
      CSS.highlights.set("trykt", new Highlight(r.range || funne.range));
    }
  }

  function trykkNamn(knapp) {
    if (!knapp.dataset.rolle) return;
    // Same namnet ein gong til let att kortet; eit anna namn, um det so er
    // same rolla lenger nede, flyt det dit.
    if (merkt === knapp && ope()) { latAtt(); return; }
    var r = opna({ el: knapp }, "");
    if (!r) return;
    var nummer = ++tal;
    // Knappen kann ha lege i kopien under ei eldre rift; rifta gjev
    // same knappen i originalen.
    merkt = r.el || knapp;
    merkt.classList.add("trykt");
    hent(veg("/rolle/" + encodeURIComponent(BOK) + "/" +
      encodeURIComponent(knapp.dataset.rolle)), blad(VENTAR), nummer);
  }

  // ---- Notar --------------------------------------------------------
  // Noti stend sist i kapitlet, eller i eit anna kapittel; daa ligg ho i
  // malen «notar» paa sida. Ho opnar seg i rifta under lina, so ein
  // slepp aa leita seg attende. Utan skript er merket ei vanleg lenkja.
  function trykkNote(merke) {
    var id = merke.dataset.note;
    if (merkt && merkt.dataset.note === id && ope()) {
      latAtt();
      return true;
    }
    var mal = document.querySelector("template.notar");
    var note = document.getElementById(id) ||
      mal && mal.content.getElementById(id);
    if (!note) return false;
    var p = document.createElement("p");
    p.className = "notetekst";
    p.lang = note.lang || stykke.lang;
    p.dataset.n = merke.dataset.n;
    p.innerHTML = note.innerHTML;
    var rundt = document.createRange();
    rundt.selectNode(merke);
    var r = opna({ range: rundt }, "");
    if (!r) return false;
    blad("").appendChild(p);
    // Merket kann ha lege i kopien under ei eldre rift.
    merkt = merke.isConnected ? merke : null;
    (r.range ? Array.from(r.range.commonAncestorContainer
      .querySelectorAll(".notemerke")) : []).forEach(function (m) {
      if (m.dataset.note === id && !merkt) merkt = m;
    });
    if (merkt) merkt.classList.add("trykt");
    return true;
  }

  document.addEventListener("click", function (e) {
    // Knappen kann vera teikna paa nytt av sitt eige trykk (teiknRad);
    // daa er han ute av treet og stend ikkje lenger i rifta.
    if (!e.target.isConnected) return;
    if (e.target.closest(".rift, .fliser")) return;
    var namn = e.target.closest(".talar, .rollenamn");
    if (namn) { trykkNamn(namn); return; }
    var merke = e.target.closest(".notemerke");
    if (merke && !e.metaKey && !e.ctrlKey && trykkNote(merke)) {
      e.preventDefault();
      return;
    }
    if (e.target.closest("a, button, input, label")) {
      latAtt();
      return;
    }
    var flate = tekstflate(e.target);
    // Eit klikk som endar eit utval, let rifta staa: ein vel ofte yver
    // snittet, og ordi skal ikkje flytta seg fyrr dei er merkte.
    var vald = window.getSelection();
    if (vald && !vald.isCollapsed) return;
    if (flate) {
      var funne = under(flate, e.clientX, e.clientY);
      if (funne) {
        (funne.full ? trykkForkorting : trykkOrd)(e, flate, funne);
        return;
      }
    }
    latAtt();
  });

  // Uppslaget byrjar alt naar fingeren eller musa gjeng ned, so svaret
  // er paa veg fyrr klikket er ferdig.
  document.addEventListener("pointerdown", function (e) {
    if (e.button !== 0 || e.ctrlKey ||
        e.target.closest(".rift, a, button")) return;
    var flate = tekstflate(e.target);
    if (!flate) return;
    var funne = under(flate, e.clientX, e.clientY);
    if (!funne || funne.full) return;
    var maal = maalVed(flate), bok = bokVed(flate);
    tekstAv(ordAdr(funne.ord, maal, ordstad(flate, funne), bok))
      .catch(function () {});
    tekstAv(sogaAdr(funne.ord, maal, false, bok)).catch(function () {});
  });

  // ---- Visingi av ei tvimaalt bok -----------------------------------
  // Skjemaet verkar utan skript; her byter me paa staden, og strofa
  // lesaren er ved, stend still.
  document.addEventListener("submit", function (e) {
    var b = e.submitter;
    if (!e.target.matches(".visval") || !b) return;
    e.preventDefault();
    latAtt();
    var topp = Math.max(0, document.querySelector(".hylletopp")
      .getBoundingClientRect().bottom) +
      parseFloat(getComputedStyle(stykke).lineHeight); // ei heil line syner
    var par = Array.prototype.find.call(
      document.querySelectorAll(".strofepar"), function (p) {
        return p.getBoundingClientRect().bottom > topp;
      });
    var y = par && par.getBoundingClientRect().top;
    stykke.dataset.vising = b.value;
    e.target.querySelectorAll("button").forEach(function (k) {
      k.setAttribute("aria-pressed", k === b);
    });
    document.dispatchEvent(new Event("jump"));
    if (par) scrollBy(0, par.getBoundingClientRect().top - y);
    fetch(e.target.action, { method: "POST", redirect: "manual",
      body: new URLSearchParams({ vising: b.value }) })
      .catch(function () {});
  });

  // Ordet musa kviler paa, fær ein prikka strek (::highlight(peik) i
  // stil.css), so ein ser at kvart ord kan slaast upp. Medan musa er i
  // rørsle, syner han ikkje: ein strek som hoppar fraa ord til ord er
  // uro. Berre med mus: ein fingerskjerm hev inkje «under».
  var PEIK = window.CSS && CSS.highlights && window.Highlight &&
    window.matchMedia && matchMedia("(hover: hover)").matches;
  var KVIL = 160;     // ms musa maa standa still
  var peikTid = 0, peikHending = null, peikSynt = false;
  function peik() {
    var e = peikHending, funne = null;
    var flate = e && e.target.closest &&
      !e.target.closest(".rift, a, button") && tekstflate(e.target);
    if (flate) funne = under(flate, e.clientX, e.clientY);
    if (funne) CSS.highlights.set("peik", new Highlight(funne.range));
    else CSS.highlights.delete("peik");
    peikSynt = !!funne;
  }
  function burtPeik() {
    clearTimeout(peikTid);
    if (peikSynt) CSS.highlights.delete("peik");
    peikSynt = false;
  }
  if (PEIK) {
    // Teksten flytter seg under musa naar ein trykkjer eller rullar.
    document.addEventListener("pointerdown", burtPeik);
    addEventListener("scroll", burtPeik, { passive: true });
    document.addEventListener("pointermove", function (e) {
      if (e.pointerType !== "mouse") return;
      peikHending = e;
      burtPeik();
      peikTid = setTimeout(peik, KVIL);
    }, { passive: true });
    document.documentElement.addEventListener("mouseleave", function () {
      peikHending = null; clearTimeout(peikTid); peik();
    });
  }

  // Escape tek rift.js seg av.
})();
