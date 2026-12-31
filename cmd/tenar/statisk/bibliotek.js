// Trykk paa eit ord: uppslag. Trykk paa eit namn: rollekort. Fraa
// uppslaget: eit kort av ordet eller av replikken. Kortet til ordet, med
// fanone og flisene, er card.js.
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
  var tal = 0; // kvar rift fær eit nummer; gamle svar vert kasta
  var no = null; // ordet kortet er um: data til korti, og kvar det stend
  var esc = RiftCard.esc;

  function rydd() {
    innhald = null;
    no = null;
    RiftCard.close();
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

  // stad er kvar i boki ordet stend (ordstad); han segjer tenaren kva
  // setning han skal lesa.
  function ordAdr(ord, maal, stad, bok) {
    return veg("/ord?ord=" + encodeURIComponent(ord) + "&bok=" +
      encodeURIComponent(bok) + (maal ? "&maal=" + maal : "") + stad);
  }

  function sogaAdr(ord, maal, sitat, bok) {
    return veg("/soga?ord=" + encodeURIComponent(ord) + "&bok=" +
      encodeURIComponent(bok) + (maal ? "&maal=" + maal : "") +
      (sitat ? "&quotes=1" : ""));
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

  // expression er teksten til eit merke som eitt uppslag, utan teikni i
  // endane, eller "" naar han er for lang til aa vera eit uttrykk.
  var LONGEST = 8; // ord
  function expression(text) {
    var t = text.replace(/\s+/g, " ")
      .replace(/^[^\p{L}]+|[^\p{L}\p{M}]+$/gu, "");
    return t.split(" ").length > LONGEST ? "" : t;
  }

  // lookUpWords opnar kortet til dei merkte ordi (highlights.js).
  window.lookUpWords = function (range, text) {
    var n = range.startContainer, ord = expression(text);
    var flate = tekstflate(n.nodeType === 1 ? n : n.parentElement);
    if (flate && ord) trykkOrd(null, flate, { ord: ord, range: range });
  };

  // pressed er det eit trykk slær upp: eit uklaart uttrykk heilt, og elles
  // ordet under fingeren.
  function pressed(e, flate) {
    var m = window.unclearAt && window.unclearAt(e);
    var ord = m && expression(m.text);
    return ord && / /.test(ord) ? { ord: ord, range: m.range }
      : under(flate, e.clientX, e.clientY);
  }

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

  // ---- Bordet -------------------------------------------------------
  // Flisene til kortet (card.js) ligg paa skrivebordet til høgre for arket
  // naar det er plass til ei spalta, elles i gapet under kortet.
  var BORDLUFT = 32;  // luft mellom arket og flisene
  var FLIS = 300;     // breiddi aat ei flis; ho er den same yveralt
  var TVO = 2 * FLIS + 16; // tvo spaltor med flisar
  var bord = null;    // spalta paa skrivebordet, naar ho finst
  var topp = 0;       // kvar ho byrjar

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

  // desk gjev dei tvo spaltone n flisar skal liggja i, eller null naar dei
  // lyt liggja i gapet. Berre valet til lesaren (valde) flytter arket; eit
  // ord utan flisar gjer det ikkje, for daa vilde arket fara att og fram.
  function desk(n, valde, klikk) {
    var rift = innhald.closest(".rift");
    var ark = rift && rift.closest(".ark-flate");
    var nytt = !bord;
    if (bord) { bord.remove(); bord = null; }
    var rom = flyttArk(valde > 0, valde > 1 ? TVO : FLIS);
    if (!ark || rom < FLIS || !n) return null;
    // Flisene byrjar øvst i vindauget, so mest mogeleg syner. Er dei fyrst
    // lagde, held dei høgdi. Høgrekanten er rekna or rommet, for arket kann
    // vera midt i glidingi.
    if (nytt) topp = Rift.rull() + 24 + Math.max(0, document
      .querySelector(".hylletopp").getBoundingClientRect().bottom);
    var hogre = document.documentElement.clientWidth - rom -
      BORDLUFT - 24;
    bord = document.createElement("div");
    bord.className = "fliser paa-bordet" + (nytt ? " nytt" : "");
    bord.style.left = (hogre + BORDLUFT + scrollX) + "px";
    bord.style.top = topp + "px";
    bord.addEventListener("click", klikk);
    document.body.appendChild(bord);
    if (rom < TVO || n < 2) return [bord, bord];
    return [0, 1].map(function () {
      var d = document.createElement("div");
      d.className = "slip-column";
      return bord.appendChild(d);
    });
  }

  // peek syner avsnittet paa det andre maalet i gapet (saman.js).
  function peek(knapp) {
    var nummer = tal;
    Saman.peek(no.data.blokk).then(function (p) {
      if (nummer !== tal || !innhald || !p) return;
      innhald.querySelector(".modulrad").after(p);
      knapp.remove();
      document.dispatchEvent(new Event("jump"));
      p.scrollIntoView({ block: "nearest" });
    }).catch(function () {});
  }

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
    // Eit ordkort gøymer eitt ord; av eit uttrykk vert det ikkje noko.
    var r = opna({ range: funne.range }, RiftCard.start(ord,
      (/ /.test(ord) ? "" :
        '<button type="button" class="kortknapp" data-kort="ord">' +
        "Lag kort</button>") +
      (nr ? '<button type="button" class="kortknapp" ' +
        'data-kort="replikk">Kort av replikken</button>' : "") +
      (window.Saman && Saman.narrow() ? '<button type="button" ' +
        'class="kortknapp" data-peek>' + esc(Saman.name) + "</button>"
        : "")));
    if (!r) return;
    tal++;
    if (window.CSS && CSS.highlights && window.Highlight) {
      CSS.highlights.set("trykt", new Highlight(r.range || funne.range));
    }
    var tale = document.createRange();
    tale.selectNodeContents(flate);
    no = { range: funne.range, tale: tale,
      data: { bok: bok, del: del, nr: nr, ord: ord, tekst: tekst,
        blokk: blokkAv(flate), rolle: replikk &&
          replikk.querySelector(".talar").dataset.rolle } };
    var adr = ordAdr(ord, maal, stad, bok);
    RiftCard.open(innhald, {
      block: no.data.blokk,
      press: paaKnapp, there: ope, desk: desk,
      word: function (shown) {
        if (!shown) return tekstAv(adr);
        var neste = adr + "&shown=" + shown;
        return tekstAv(neste).then(function (html) {
          henta.delete(neste);
          henta.set(adr, Promise.resolve(html));
          return html;
        });
      },
      story: function (sitat) {
        return tekstAv(sogaAdr(ord, maal, sitat, bok));
      },
      sound: maal === "non" ? function () {
        return tekstAv(veg("/sound/word?ord=" + encodeURIComponent(ord) +
          "&bok=" + encodeURIComponent(BOK)));
      } : null
    });
  }

  // paaKnapp er knappane under kortet som er um boki.
  function paaKnapp(b) {
    if ("peek" in b.dataset) peek(b);
    else if (b.dataset.kort) {
      lagKort(b, Object.assign({}, no.data, { slag: b.dataset.kort }),
        b.dataset.kort === "ord" ? no.range : no.tale);
    }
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
      encodeURIComponent(knapp.dataset.rolle)), blad(RiftCard.waiting),
      nummer);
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
      var funne = pressed(e, flate);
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
    var funne = pressed(e, flate);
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
