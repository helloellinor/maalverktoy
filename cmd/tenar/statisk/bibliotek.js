// Trykk paa eit ord: uppslag. Trykk paa eit namn: rollekort. Fraa
// uppslaget: eit kort av ordet eller av replikken.
//
// Gjeld i grammatikken (#innhald .bolk) og i Ibsen-stykka
// (.stykkeark). Svaret opnar seg i ei rift under lina (rift.js). Ordet
// som er trykt, vert merkt gult medan rifta er open, med CSS Custom
// Highlight naar nettlesaren kann det.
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
      if (!r.ok) throw new Error(r.status);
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

  function ordAdr(ord, maal) {
    return veg("/ord?ord=" + encodeURIComponent(ord) + "&bok=" +
      encodeURIComponent(BOK) + (maal ? "&maal=" + maal : ""));
  }

  // maalVed gjev maalet paa den sida av eit strofepar flata stend paa.
  function maalVed(flate) {
    var s = flate.closest(".strofepar .side");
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

  function ordVed(x, y) {
    var c = caret(x, y);
    if (!c || !c.node || c.node.nodeType !== 3) return null;
    var t = c.node.data, a = c.off, b = c.off;
    var bindestrek = function (i) {
      return (t[i] === "-" || t[i] === "’" || t[i] === "'") &&
        BOKSTAV.test(t[i - 1] || "") && BOKSTAV.test(t[i + 1] || "");
    };
    while (a > 0 && (BOKSTAV.test(t[a - 1]) || bindestrek(a - 1))) a--;
    while (b < t.length && (BOKSTAV.test(t[b]) || bindestrek(b))) b++;
    if (a === b) return null;
    var range = document.createRange();
    range.setStart(c.node, a);
    range.setEnd(c.node, b);
    // Caret-API-et gjev næraste ord sjølv i margen; fingeren skal
    // vera paa ordet.
    var rr = range.getBoundingClientRect();
    if (x < rr.left - 4 || x > rr.right + 4 ||
        y < rr.top - 4 || y > rr.bottom + 4) return null;
    return { ord: t.slice(a, b), range: range };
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
  function lagKort(knapp, data) {
    var skjema = new URLSearchParams(data);
    knapp.disabled = true;
    fetch(veg("/kort"), { method: "POST", body: skjema })
      .then(function (r) {
        if (!r.ok) throw new Error(r.status);
        return r.json();
      }).then(function (j) {
        knapp.classList.add("lagra");
        knapp.textContent = "✓ " + knapp.textContent;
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
        }).catch(function () { knapp.disabled = false; });
      });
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
    var p = el.closest("#innhald .bolk p");
    return p && !el.closest(".oppsett") ? p : null;
  }

  // ---- Flisene -------------------------------------------------------
  // Uppslaget i rifta er eit samandrag. Det fulle ligg i flisene: kvar
  // modul er eit blad papir paa skrivebordet, til høgre for arket naar
  // det er plass til ei spalta, elles i gapet under samandraget. Lesaren
  // vel kva modular som er opne, og valet vert hugsa til neste ord.
  var MODULAR = [
    ["ordbok", "Ordbøker"], ["uttale", "Uttale"], ["upphav", "Upphav"],
    ["boygning", "Bøygning"], ["sitat", "Sitat"]
  ];
  var FRAA_SOGA = { upphav: true, boygning: true, sitat: true };
  var LAGER = "opne-modular";
  var BORDLUFT = 32;  // luft mellom arket og flisene
  var MINST = 260;    // smalaste flis paa bordet
  var TVO = 540;      // rom nok til tvo spaltor med flisar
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

  function sogaAdr(ord, maal) {
    return veg("/soga?ord=" + encodeURIComponent(ord) + "&bok=" +
      encodeURIComponent(BOK) + (maal ? "&maal=" + maal : ""));
  }

  function reinKlassa(k) {
    return (k || "").replace(/[·,]/g, " ").replace(/\s+/g, " ").trim();
  }

  // klassedel vel den delen av ei flis som høver til fana som er open:
  // fyrst heile klassa, so berre ordklassa, so den fyrste.
  function klassedel(rot) {
    var delar = rot.querySelectorAll(".klassedel");
    if (!delar.length) return null;
    return likast(Array.from(delar), u.klassa, "klassa") || delar[0];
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
      var e = likast(u.soga.endingar, k, "endingar");
      // Eit upphav utan ordklassa gjeld for alle.
      var s = likast(u.soga.steg, k, "steg") ||
        u.soga.steg.find(function (t) { return !t.dataset.steg; });
      if (e) p.querySelector(".endingar").textContent =
        e.content.textContent;
      if (s) p.querySelector(".steg").replaceChildren(
        s.content.cloneNode(true));
    });
  }

  function byteFane(nr) {
    var p = innhald.querySelectorAll(".ordet");
    p.forEach(function (o, i) { o.toggleAttribute("data-gøymd", i !== nr); });
    u.klassa = p[nr].dataset.klassa;
    var f = p[nr].querySelectorAll(".fane")[nr];
    if (f) f.focus({ preventScroll: true });
    leggFliser();
  }

  // teiknRad: ein knapp per modul. Ein modul som er paa veg, stend
  // grautt; ein som ikkje fanst for dette ordet, fell burt.
  function teiknRad() {
    var rad = innhald && innhald.querySelector(".modular");
    if (!rad) return;
    var opne = synte(), h = "";
    MODULAR.forEach(function (m) {
      var namn = m[0], mm = u.maler[namn];
      var ferdig = FRAA_SOGA[namn] ? u.sogaFerdig : u.ordFerdig;
      // Uttalen finst berre for norrønt, so ingen ventar paa han.
      if (!mm && (ferdig || namn === "uttale")) return;
      h += '<button type="button" data-modul="' + namn + '"' +
        (mm ? ' aria-pressed="' + (opne.indexOf(namn) >= 0) + '"'
          : " disabled") + ">" + m[1] +
        (mm && mm.tal ? ' <span class="tal">' + esc(mm.tal) + "</span>"
          : "") + "</button>";
    });
    rad.innerHTML = h;
  }

  function nyFlis(namn) {
    var f = document.createElement("section");
    f.className = "flis papir";
    f.dataset.modul = namn;
    f.dataset.blokk = u.data.blokk || ""; // til kort (pronounce.js)
    f.appendChild(mal(namn));
    var val = klassedel(f);
    f.querySelectorAll(".klassedel").forEach(function (d) {
      if (d !== val) d.remove();
    });
    if (namn === "ordbok") silOrdbok(f);
    if (namn === "boygning" && val) visMaal(f, sistMaal());
    if (namn === "sitat") prikkar(f);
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

  function sistMaal() {
    try { return localStorage.getItem(MAALLAGER) || ""; }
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

  // prikkar: eit sitat um gongen, og ein prikk for kvart, etter aar.
  // Sitati ligg oppaa kvarandre, so flisa held høgdi.
  function prikkar(f) {
    var alle = Array.from(f.querySelectorAll("figure"));
    var k = ordklassa(u.klassa);
    var med = alle.filter(function (s) {
      var x = ordklassa(s.dataset.klassa);
      return !x || x === k;
    });
    if (!med.length) med = alle;
    med = med.slice(0, 12).sort(function (a, b) {
      return a.dataset.aar - b.dataset.aar;
    });
    var fyrst = alle.find(function (s) { return med.indexOf(s) >= 0; });
    alle.forEach(function (s) { if (med.indexOf(s) < 0) s.remove(); });
    var rad = f.querySelector(".prikkar");
    if (med.length < 2) { rad.remove(); return; }
    med.forEach(function (s) {
      s.toggleAttribute("data-gøymd", s !== fyrst);
      var b = document.createElement("button");
      b.type = "button";
      b.className = "prikk";
      b.setAttribute("aria-label", s.dataset.aar || "utan år");
      b.setAttribute("aria-current", s === fyrst);
      b.addEventListener("click", function () {
        med.forEach(function (x, i) {
          x.toggleAttribute("data-gøymd", x !== s);
          rad.children[i].setAttribute("aria-current", x === s);
        });
      });
      rad.appendChild(b);
    });
  }

  // leggFliser legg dei opne flisene paa bordet eller i gapet.
  // flyttArk gjev plass til flisene attmed arket, eller legg arket
  // attende midt paa bordet. Oppsettet vert rett med ein gong; det ein
  // ser, er ein transform som glid fraa den gamle staden, so
  // nettlesaren teiknar arket éin gong og berre skyv det. treng er
  // breiddi flisene helst vil ha. Gjev rommet til høgre for arket.
  var GLID = 260, gliande = [];
  function flyttArk(vil, treng) {
    var alle = Array.prototype.slice.call(document.querySelectorAll(
      ".ark-flate, #innhald .bolk, .delnav"));
    var fyrr = alle.map(function (e) { return e.getBoundingClientRect(); });
    // Svari kjem i tvo umgangar. Er arket alt paa veg naar den andre
    // kjem, maaler me der det skal enda, og let det so glida vidare.
    var tid = gliande.map(function (a) { return a.currentTime; });
    gliande.forEach(function (a) { a.finish(); });
    var rot = document.documentElement;
    var ark = document.querySelector(".ark-flate") ||
      document.querySelector("#innhald .bolk");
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
      if (rom() < MINST) rot.classList.remove("med-fliser");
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
    var l = opneModular().filter(function (n) { return u.maler[n]; });
    return smal() ? l.slice(-2) : l;
  }

  function leggFliser() {
    if (!u || !ope()) return;
    var gap = innhald.querySelector(".fliser.i-gapet");
    var rift = innhald.closest(".rift");
    var ark = rift && rift.closest("#innhald .bolk, .ark-flate");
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
    var rom = flyttArk(!smal() && valde > 0, valde > 1 ? TVO : MINST);
    var maal = gap;
    if (ark && rom >= MINST && namn.length) {
      // Flisene byrjar øvst i vindauget, so mest mogeleg syner. Er dei
      // fyrst lagde, held dei høgdi. Høgrekanten er rekna or rommet, for
      // arket kann vera midt i glidingi.
      if (nytt) u.topp = Rift.rull() + 24 + document.querySelector(
        ".hylletopp").getBoundingClientRect().bottom;
      var hogre = document.documentElement.clientWidth - rom -
        BORDLUFT - 24;
      bord = document.createElement("div");
      bord.className = "fliser paa-bordet" + (nytt ? " nytt" : "") +
        (rom >= TVO ? " tvo" : "");
      bord.style.left = (hogre + BORDLUFT + scrollX) + "px";
      bord.style.top = u.topp + "px";
      bord.style.setProperty("--flisbreidd",
        Math.min(rom >= TVO ? 720 : 340, rom) + "px");
      bord.addEventListener("click", paaKlikk);
      document.body.appendChild(bord);
      maal = bord;
    }
    namn.forEach(function (n) { maal.appendChild(nyFlis(n)); });
  }

  function veksle(namn) {
    // Ei flis som er vald, men ikkje fekk plass, gjeng ut or valet; elles
    // vilde ho dukka upp naar ein let att ei onnor.
    var syner = synte(), l = opneModular().filter(function (n) {
      return n !== namn && (!u.maler[n] || syner.indexOf(n) >= 0);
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
    else if (b.dataset.maalval) {
      try { localStorage.setItem(MAALLAGER, b.dataset.maalval); }
      catch (feil) {}
      visMaal(b.closest(".flis"), b.dataset.maalval);
    } else if (b.dataset.kort) {
      lagKort(b, Object.assign({}, u.data, { slag: b.dataset.kort }));
    }
  }

  function mottak(html, nummer, fraaSoga, fraaUttale) {
    if (nummer !== tal || !u) return;
    var t = document.createElement("template");
    t.innerHTML = html;
    var pl = t.content.querySelector(".plator");
    if (pl) {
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
    if (fraaSoga) u.sogaFerdig = true;
    else if (!fraaUttale) u.ordFerdig = true;
    fyllPlator();
    teiknRad();
    leggFliser();
  }

  var gjenteikn = 0;
  addEventListener("resize", function () {
    clearTimeout(gjenteikn);
    gjenteikn = setTimeout(leggFliser, 120);
  });

  // blokkAv er den varige id-en til blokki ordet stend i.
  function blokkAv(flate) {
    var b = flate.closest("[data-b]") || flate;
    return b.dataset.b || b.id;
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
      tekst = setningAv(flate, funne.range);
    }
    var ord = funne.ord, maal = maalVed(flate);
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
      "</div>" + '<div class="fliser i-gapet"></div>');
    if (!r) return;
    var nummer = ++tal;
    if (window.CSS && CSS.highlights && window.Highlight) {
      CSS.highlights.set("trykt", new Highlight(r.range || funne.range));
    }
    u = { maler: {}, klassa: "", soga: null, ordFerdig: false,
      sogaFerdig: false,
      data: { bok: BOK, del: del, nr: nr, ord: ord, tekst: tekst,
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
    tekstAv(ordAdr(ord, maal)).then(function (html) {
      mottak(html, nummer, false);
    }).catch(function () {
      if (nummer !== tal || !u) return;
      innhald.querySelector(".ventar").outerHTML = '<p class="feil">–</p>';
      u.ordFerdig = true;
      teiknRad();
    });
    tekstAv(sogaAdr(ord, maal)).then(function (html) {
      mottak(html, nummer, true);
    }).catch(function () {
      if (nummer !== tal || !u) return;
      u.sogaFerdig = true;
      teiknRad();
    });
  }

  function trykkNamn(knapp) {
    if (!knapp.dataset.rolle) return;
    var r = opna({ el: knapp }, VENTAR);
    if (!r) return;
    var nummer = ++tal;
    // Knappen kann ha lege i kopien under ei eldre rift; rifta gjev
    // same knappen i originalen.
    merkt = r.el || knapp;
    merkt.classList.add("trykt");
    hent(veg("/rolle/" + encodeURIComponent(BOK) + "/" +
      encodeURIComponent(knapp.dataset.rolle)), innhald, nummer);
  }

  document.addEventListener("click", function (e) {
    // Knappen kann vera teikna paa nytt av sitt eige trykk (teiknRad);
    // daa er han ute av treet og stend ikkje lenger i rifta.
    if (!e.target.isConnected) return;
    if (e.target.closest(".rift, .fliser")) return;
    var namn = e.target.closest(".talar, .rollenamn");
    if (namn) { trykkNamn(namn); return; }
    if (e.target.closest("a, button, input, label")) {
      latAtt();
      return;
    }
    var flate = tekstflate(e.target);
    var vald = window.getSelection();
    if (flate && (!vald || vald.isCollapsed)) {
      var funne = ordVed(e.clientX, e.clientY);
      if (funne) { trykkOrd(e, flate, funne); return; }
    }
    latAtt();
  });

  // Uppslaget byrjar alt naar fingeren eller musa gjeng ned, so svaret
  // er paa veg fyrr klikket er ferdig.
  document.addEventListener("pointerdown", function (e) {
    if (e.button !== 0 || e.target.closest(".rift, a, button")) return;
    var flate = tekstflate(e.target);
    if (!flate) return;
    var funne = ordVed(e.clientX, e.clientY);
    if (!funne) return;
    var maal = maalVed(flate);
    tekstAv(ordAdr(funne.ord, maal)).catch(function () {});
    tekstAv(sogaAdr(funne.ord, maal)).catch(function () {});
  });

  // ---- Visingi av ei tvimaalt bok -----------------------------------
  // Skjemaet verkar utan skript; her byter me paa staden, og strofa
  // lesaren er ved, stend still.
  document.addEventListener("submit", function (e) {
    var b = e.submitter;
    if (!e.target.matches(".visval") || !b) return;
    e.preventDefault();
    latAtt();
    var topp = document.querySelector(".hylletopp")
      .getBoundingClientRect().bottom +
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
    if (e && e.target.closest &&
        !e.target.closest(".rift, a, button") && tekstflate(e.target)) {
      funne = ordVed(e.clientX, e.clientY);
    }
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

  // Escape og htmx-byte tek rift.js seg av.
})();
