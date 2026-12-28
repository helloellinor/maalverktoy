// Rifta: arket opnar seg under lina du trykte paa.
//
// Same rifta for alt som opnar seg i ei bok: uppslag, rollekort, og
// lukene i grammatikken (Vis, Forkortingar, Om). Tri reglar:
//
//   1. Snittet gjeng under ei LINA, ikkje mellom to blokker. Daa er eit
//      avsnitt paa ti tusen teikn ikkje verre enn eit svar paa to ord.
//   2. Lina du les, stend still. Berre det som er under snittet flyt
//      nedover; ingen rulling fyre, ingen rulling i kvar biletramme.
//   3. Snittet er ei maske. Blokka vert teikna to gonger: ho sjølv,
//      klipt over lina, og ein kopi, klipt under. Lineskifta vert
//      dei same til pikselen, og ingenting i treet flyt paa seg.
//
// Arket ligg paa skrivebordet. Rifta skjer det tvers over under lina,
// og skrivebordet kjem fram i gapet. Medan ho er open, er arket to
// papirstykke med kvar sin skugge (stil.css, .riftstykke), og permane
// er tvo stykke dei òg (.riftperm).
//
// Den gamle rifta delte arket mellom blokker, rulla sida til snittet,
// opna seg baae vegar og flytte blokker inn i eit nytt ark. Maalt:
// 140 px hopp fyre opninga (635 paa telefon), og 87-635 px fraa staden
// etter lukking. Sjaa .context/framlegg-papir.html.
//
// The Safari extension (safari/rift) runs a copy of this file on other
// people's pages. val.page is what is different there (sheet.js):
//   find(range)  { sheet, block, y }, or null where no clean cut is
//   host(box)    the element that holds the rift, out of the site's reach
//   again(n)     whether the cut is still clean, at another width
//   holds(n)     whether the page took the cut; the rift is still shut
//   gap(n)       { left, width } of the gap in the window
//   top()        the bottom of what lies over the top of the page
// There the page keeps its own sheet: no pieces of paper, no classes and
// no events, and every style is «important». Without val.page all is as
// it was.
(function () {
  "use strict";

  var TID = 340;      // same som --riftetid
  var INNRYKK = 14;   // minste luft fraa arkkanten til innhaldet
  var still = matchMedia("(prefers-reduced-motion: reduce)");
  function mjuk() { return !still.matches; }
  var no = null;      // den opne rifta
  var gaar = null;    // ei rift som er i ferd med aa lata seg att

  function stong() { return document.querySelector(".topp, .hylletopp"); }
  function toppline(n) {
    if (n && n.page) return n.page.top();
    var s = stong();
    return s ? Math.max(0, s.getBoundingClientRect().bottom) : 0;
  }

  // move rullar sida for lesaren. «jump» segjer at det ikkje er han sjølv
  // som gjer det (plass.js).
  function move(top, smooth, n) {
    if (!n.page) document.dispatchEvent(new Event("jump"));
    scrollBy({ top: top, behavior: smooth ? "smooth" : "auto" });
  }

  function arkAv(el) {
    return el && el.closest ? el.closest(".ark-flate") : null;
  }

  // eininga er barnet av arket som held el: det som vert klipt.
  function eininga(el, ark) {
    while (el && el.parentElement !== ark) el = el.parentElement;
    return el;
  }

  function erBlokk(el) {
    var d = getComputedStyle(el).display;
    return d === "block" || d === "list-item" || d === "flex" ||
      d === "grid" || d === "table";
  }

  // snittUnder gjev y (i vindauget) for snittet under lina som held
  // rect, inne i blokka L. Lina er rekna av linehøgda, so snittet ligg
  // mellom to liner og aldri gjenom bokstavar.
  function snittUnder(rect, L) {
    var s = getComputedStyle(L);
    var lr = L.getBoundingClientRect();
    var lh = parseFloat(s.lineHeight);
    if (!lh) lh = parseFloat(s.fontSize) * 1.2;
    var topp = lr.top + parseFloat(s.paddingTop) + parseFloat(s.borderTopWidth);
    var botn = lr.bottom - parseFloat(s.paddingBottom) -
      parseFloat(s.borderBottomWidth);
    var midt = (rect.top + rect.bottom) / 2;
    var i = Math.max(0, Math.floor((midt - topp) / lh));
    return Math.min(botn, topp + (i + 1) * lh);
  }

  function linjeblokk(node) {
    var el = node.nodeType === 1 ? node : node.parentElement;
    while (el && !erBlokk(el)) el = el.parentElement;
    return el;
  }

  // sti og fylg: ein node i kopien har same plass i originalen.
  function sti(rot, node) {
    var s = [];
    while (node && node !== rot) {
      s.unshift(Array.prototype.indexOf.call(node.parentNode.childNodes,
        node));
      node = node.parentNode;
    }
    return node === rot ? s : null;
  }
  function fylg(rot, s) {
    var n = rot;
    for (var i = 0; i < s.length && n; i++) n = n.childNodes[s[i]];
    return n;
  }
  function tilOriginal(range) {
    if (!no || !no.kopi) return range;
    // Eit utval kann byrja yver snittet og enda under.
    var k = no.kopi;
    var a = k.contains(range.startContainer) && sti(k, range.startContainer);
    var b = k.contains(range.endContainer) && sti(k, range.endContainer);
    if (!a && !b) return range;
    var r = range.cloneRange();
    if (a) r.setStart(fylg(no.blokk, a), range.startOffset);
    if (b) r.setEnd(fylg(no.blokk, b), range.endOffset);
    return r;
  }

  // syner segjer um det som stend ved y (i vindauget) i el, er paa den
  // sida av snittet som er teikna.
  function syner(el, y) {
    if (!no || !no.kopi) return true;
    var over = no.blokk.contains(el);
    if (!over && !no.kopi.contains(el)) return true;
    var topp = (over ? no.blokk : no.kopi).getBoundingClientRect().top;
    return over === (y - topp < no.snitt);
  }

  // punktet er der lukene opnar seg: 40 % ned i leseflata.
  function punktAnker(ark) {
    var tl = toppline();
    var y = tl + (innerHeight - tl) * 0.4;
    var ar = ark.getBoundingClientRect();
    var x = ar.left + ar.width / 2;
    var bitar = Array.prototype.slice.call(ark.children).filter(function (e) {
      return !e.matches(".rift, .note-strip") && e.getClientRects().length;
    });
    if (!bitar.length) return null;
    var fyrste = bitar[0].getBoundingClientRect();
    if (y <= fyrste.top) return { el: bitar[0], y: topp(bitar[0]) };
    for (var i = 0; i < bitar.length; i++) {
      var r = bitar[i].getBoundingClientRect();
      if (y >= r.bottom) continue;
      var c = document.caretRangeFromPoint ? document.caretRangeFromPoint(x, y)
        : null;
      if (c && bitar[i].contains(c.startContainer) &&
          c.startContainer.nodeType === 3) {
        if (linjeblokk(c.startContainer) && c.getBoundingClientRect().height) {
          return { el: bitar[i], y: underLina(c) };
        }
      }
      return { el: bitar[i], y: botn(bitar[i]) };
    }
    var siste = bitar[bitar.length - 1];
    return { el: siste, y: botn(siste) };
  }

  // Kvar snittet er, kjem an paa breiddi. Difor er staden ein funksjon,
  // so han kann finnast paa nytt naar vindauget vert eit anna.
  function topp(el) {
    return function () { return el.getBoundingClientRect().top; };
  }
  function botn(el) {
    return function () { return el.getBoundingClientRect().bottom; };
  }
  // underLina er snittet under ordet. Er det delt, stend det siste av det
  // paa lina under, og rifta opnar seg der.
  function underLina(range) {
    return function () {
      var alle = range.getClientRects();
      var r = alle[alle.length - 1] || range.getBoundingClientRect();
      var L = linjeblokk(range.startContainer);
      // Radene i ei tavla hev luft imillom seg, so linone kann ikkje
      // teljast; der gjeng snittet under heile rada.
      if (L && L.matches("table")) {
        return range.startContainer.parentElement.closest("tr, caption")
          .getBoundingClientRect().bottom;
      }
      return L ? snittUnder(r, L) : r.bottom;
    };
  }

  function px(v) { return Math.round(v * 100) / 100 + "px"; }

  // set is a style of the cut. The site may have an «important» of its own.
  function set(n, el, name, value) {
    el.style.setProperty(name, value, n.page ? "important" : "");
  }

  // giStil gives the block the style it had. WebKit leaves an empty
  // attribute behind unless it is read before it is removed.
  function giStil(n) {
    n.blokk.getAttribute("style");
    if (n.stil === null) n.blokk.removeAttribute("style");
    else n.blokk.setAttribute("style", n.stil);
  }

  // legg skjer blokki ved snittet og legg rifta, som er att, i det.
  function legg(n) {
    var blokk = n.blokk, rift = n.rift, innhald = n.innhald, ark = n.ark;
    var br = blokk.getBoundingClientRect();
    var h = br.height;
    var c = Math.max(0, Math.min(h, Math.round(n.y() - br.top)));
    var neste = blokk.nextElementSibling;
    var nesteTopp = neste ? neste.getBoundingClientRect().top : null;
    var kopi = null;
    var bs = getComputedStyle(blokk);
    if (c > 0 && c < h - 1) {
      kopi = blokk.cloneNode(true);
      if (!n.page && blokk.id && !blokk.dataset.b) {
        kopi.dataset.b = blokk.id;
      }
      // data-of er id-en i originalen, til merki (highlights.js).
      [kopi].concat(Array.from(kopi.querySelectorAll("[id]")))
        .forEach(function (e) {
          if (e.id && !n.page) e.dataset.of = e.id;
          e.removeAttribute("id");
        });
      if (n.page) {
        set(n, kopi, "overflow-anchor", "none");
        // The copy of a list item is not one more in the count.
        set(n, kopi, "counter-increment", "list-item 0");
      } else {
        kopi.classList.remove("landa");
        kopi.classList.add("riftkopi");
      }
      kopi.setAttribute("aria-hidden", "true");
      // Innrykk og toppmarg kann koma av syskenet fyre; kopien har eit
      // anna sysken, so han fær dei same verdiane beinveges.
      set(n, kopi, "text-indent", bs.textIndent);
      var vidt = "-100vw";
      set(n, blokk, "clip-path", "polygon(" + vidt + " -100vh, " +
        "200vw -100vh, 200vw " + c + "px, " + vidt + " " + c + "px)");
      set(n, kopi, "clip-path", "polygon(" + vidt + " " + c + "px, 200vw " +
        c + "px, 200vw 200vh, " + vidt + " 200vh)");
      blokk.parentNode.insertBefore(rift, blokk.nextSibling);
      rift.parentNode.insertBefore(kopi, rift.nextSibling);
      // Rett geometrien med maaling i staden for aa rekne paa gap og
      // margar: rifta skal byrja ved snittet, kopien skal liggja beint
      // oppaa originalen naar rifta er att.
      set(n, blokk, "margin-bottom",
        px(parseFloat(bs.marginBottom) - (h - c)));
      set(n, kopi, "margin-top", px(-c));
      for (var i = 0; i < 3; i++) {
        var d1 = br.top + c - rift.getBoundingClientRect().top;
        if (Math.abs(d1) > 0.5) {
          set(n, blokk, "margin-bottom",
            px(parseFloat(blokk.style.marginBottom) + d1));
        }
        var d2 = blokk.getBoundingClientRect().top -
          kopi.getBoundingClientRect().top;
        if (Math.abs(d2) > 0.5) {
          set(n, kopi, "margin-top",
            px(parseFloat(kopi.style.marginTop) + d2));
        }
        if (Math.abs(d1) <= 0.5 && Math.abs(d2) <= 0.5) break;
      }
    } else {
      if (c <= 0) blokk.parentNode.insertBefore(rift, blokk);
      else blokk.parentNode.insertBefore(rift, blokk.nextSibling);
    }
    // Det som kjem etter, skal staa der det stod naar rifta er att.
    if (neste && nesteTopp !== null) {
      for (var j = 0; j < 3; j++) {
        var d3 = nesteTopp - neste.getBoundingClientRect().top;
        if (Math.abs(d3) <= 0.5) break;
        var sist = kopi || rift;
        var m = parseFloat(sist.style.marginBottom ||
          getComputedStyle(sist).marginBottom);
        set(n, sist, "margin-bottom", px(m + d3));
      }
    }
    n.kopi = kopi;
    n.snitt = c;
    if (n.page && !n.page.holds(n)) return false;

    // Gapet gjeng tvers over heile arket; innhaldet i det stend i lodd
    // med satsen.
    var ar = n.page ? n.page.gap(n) : ark.getBoundingClientRect();
    var rl = rift.getBoundingClientRect();
    var ml = parseFloat(getComputedStyle(rift).marginLeft);
    var plass = rl.width;
    set(n, rift, "width", px(ar.width));
    set(n, rift, "max-width", "none");
    set(n, rift, "margin-left", px(ml + (ar.left - rl.left)));
    // A column of someone else's page may grow with what is in it, so
    // there the gap takes no more room than the column gives.
    set(n, rift, "margin-right", n.page
      ? px(plass - ar.width - (ml + ar.left - rl.left)) : "0px");
    rl = rift.getBoundingClientRect();
    var br2 = blokk.getBoundingClientRect();
    innhald.style.paddingLeft = px(Math.max(INNRYKK, br2.left - rl.left));
    var hogre = px(Math.max(INNRYKK, rl.right - br2.right));
    innhald.style.paddingRight = n.att.style.right = hogre;
    // Kode kann vera rulla til sides; dei tvo halvone fylgjest aat.
    if (kopi && blokk.scrollWidth > blokk.clientWidth) {
      kopi.scrollLeft = blokk.scrollLeft;
      [[blokk, kopi], [kopi, blokk]].forEach(function (p) {
        p[0].addEventListener("scroll", function () {
          if (p[1].isConnected) p[1].scrollLeft = p[0].scrollLeft;
        });
      });
    }
    return true;
  }

  // leggOm tek rifta ut og legg henne paa nytt: med ei onnor breidd hev
  // baade linone og arket flutt seg.
  function leggOm(n) {
    if (!n.page) n.ark.classList.remove("riven");
    if (n.kopi) n.kopi.remove();
    // An extension page in the gap loads anew when it is moved (sheet.js).
    n.rift.remove();
    giStil(n);
    n.boks.classList.remove("open");
    n.rift.setAttribute("style", n.riftstil);
    if (!n.riftstil) n.rift.removeAttribute("style");
    n.maske.style.transition = "none";
    if (n.page && !n.page.again(n) || !legg(n)) { lukk(true); return; }
    n.boks.classList.add("open");
    skjer(n);
    void n.rift.offsetHeight;
    n.maske.style.transition = "";
    n.skuv = 0;
    seg(n);
  }

  // ---- Opne ---------------------------------------------------------
  //   anker: { range } | { el } | { punkt: true }
  //   fyll(innhald): legg innhaldet inn
  //   val: { vedLukk, eigar, page }
  // Null: there is nowhere to open it. The page is then as it was.
  function opne(anker, fyll, val) {
    val = val || {};
    var range = anker.range ? tilOriginal(anker.range) : null;
    if (anker.el && no && no.kopi && no.kopi.contains(anker.el)) {
      var s0 = sti(no.kopi, anker.el);
      if (s0) anker = { el: fylg(no.blokk, s0) };
    }
    lukk(true);
    fullfør();

    var el, y, stad = null;
    var rotstil = document.documentElement.getAttribute("style");
    if (val.page) {
      // The browser is not to scroll while a strange page is measured.
      document.documentElement.style.overflowAnchor = "none";
      stad = val.page.find(range);
      if (!stad) { giRotstil(val.page, rotstil); return null; }
    } else if (range) {
      el = range.startContainer.nodeType === 1 ? range.startContainer
        : range.startContainer.parentElement;
      y = underLina(range);
    } else if (anker.el) {
      el = anker.el;
      y = botn(el);
    }
    var ark = stad ? stad.sheet : arkAv(el) ||
      document.querySelector(".ark-flate");
    if (!ark) return null;
    if (anker.punkt) {
      var p = punktAnker(ark);
      if (!p) return null;
      el = p.el; y = p.y;
    }
    if (stad) y = stad.y;
    var blokk = stad ? stad.block : eininga(el, ark);
    if (!blokk) return null;

    var boks = div("rift");
    // Arket kann vera dansk; rifta er nynorsk, so skjermlesaren les
    // henne med rett uttale.
    boks.lang = "nn";
    if (!val.page) {
      ["over", "under"].forEach(function (d) {
        boks.append(div("riftperm " + d), div("riftstykke papir " + d),
          div("riftstykke papir framsida " + d));
      });
    }
    var maske = div("riftmaske"), pakke = div("riftpakke"),
      innhald = div("riftinnhald");
    boks.appendChild(maske).appendChild(pakke).appendChild(innhald);
    var rift = val.page ? val.page.host(boks) : boks;
    var att = document.createElement("button");
    att.type = "button";
    att.className = "rift-att";
    att.setAttribute("aria-label", "Lat att");
    // Krossen er teikna (stil.css), so han stend midt i ringen. Skinna
    // rekk heile gapet, so knappen fylgjer med naar det er høgt.
    var skinna = div("rift-rail");
    skinna.appendChild(att);
    pakke.appendChild(skinna);
    // The listener on the document does not see into the extension's box.
    if (val.page) att.addEventListener("click", function () { lukk(); });

    var stil = blokk.getAttribute("style");
    no = {
      page: val.page, boks: boks, maske: maske,
      riftstil: rift.getAttribute("style") || "",
      rotstil: rotstil,
      rift: rift, innhald: innhald, att: skinna, kopi: null, blokk: blokk,
      stil: stil, ark: ark, y: y, vedLukk: val.vedLukk,
      eigar: val.eigar || "", skuv: 0, rullTil: 0, snitt: 0
    };
    if (!legg(no)) {
      var burt = no;
      no = null;
      burt.vedLukk = null;
      rydd(burt);
      return null;
    }
    no.line = scrollY + y();
    if (!val.page) blokk.dataset.riftStil = stil === null ? "" : stil;
    document.documentElement.style.overflowAnchor = "none";

    fyll(innhald);
    skjer(no);

    void rift.offsetHeight;
    boks.classList.add("open");

    rom(no);
    seg(no);
    return { innhald: innhald, range: range, rift: rift,
      el: anker.el || null };
  }

  // rom: ber det ikkje, rull ein gong, mjukt, so heile opninga syner.
  // Aldri so langt at lina du trykte paa kjem under stonga.
  function rom(n) {
    var hoeg = n.innhald.offsetHeight;
    var over = n.rift.getBoundingClientRect().top + hoeg + 16 - innerHeight;
    var maks = (n.line - scrollY - 40) - toppline(n) - 12;
    var s = Math.round(Math.min(over, maks));
    if (s > 0) {
      n.skuv += s;
      n.rullTil = Math.round(scrollY + s);
      move(s, mjuk(), n);
    }
  }

  // grew: what lies in the gap has another height now. If the reader has
  // moved the page since (stay), it is left where it is.
  function grew(stay) {
    if (!no) return;
    // On the way still: count from where the page will come to rest.
    if (no.skuv) no.skuv -= no.rullTil - Math.round(scrollY);
    if (stay) no.skuv = 0; else rom(no);
  }

  function div(kind) {
    var d = document.createElement("div");
    d.className = kind;
    return d;
  }

  // seg: kopien er komen eller faren, og merki lyt teiknast paa nytt.
  function seg(n) {
    if (!n.page) document.dispatchEvent(new Event("rift"));
  }

  // skjer maaler dei to stykki og legg arket sitt eige stoff av.
  function skjer(n) {
    if (n.page) return;
    var a = n.ark.getBoundingClientRect(), r = n.rift.getBoundingClientRect();
    n.rift.style.setProperty("--over", px(r.top - a.top));
    n.rift.style.setProperty("--under", px(a.bottom - r.bottom));
    n.ark.classList.add("riven");
  }
  var breidd = innerWidth;
  addEventListener("resize", function () {
    if (breidd !== innerWidth) fullfør();
    if (no) (breidd === innerWidth ? skjer : leggOm)(no);
    breidd = innerWidth;
  });

  // ---- Lukk ---------------------------------------------------------
  function rydd(n) {
    if (!n.page) n.ark.classList.remove("riven");
    if (n.rift.parentNode) n.rift.remove();
    if (n.kopi && n.kopi.parentNode) n.kopi.remove();
    giStil(n);
    delete n.blokk.dataset.riftStil;
    giRotstil(n.page, n.rotstil);
    if (n.vedLukk) n.vedLukk();
    seg(n);
  }

  function giRotstil(page, stil) {
    var rot = document.documentElement;
    rot.style.overflowAnchor = "";
    if (page && stil === null && !rot.getAttribute("style")) {
      rot.removeAttribute("style");
    }
  }

  function fullfør() {
    if (!gaar) return;
    var n = gaar;
    gaar = null;
    clearTimeout(n.timar);
    rydd(n);
  }

  function lukk(snøgt) {
    if (!no) return false;
    var n = no;
    no = null;
    // Rulla vi for aa faa plass, gjeng vi attende same vegen - men
    // berre um lesaren ikkje har rulla sjølv i mellomtidi.
    if (n.skuv && Math.abs(Math.round(scrollY) - n.rullTil) < 4) {
      move(-n.skuv, !snøgt && mjuk(), n);
    } else if (!snøgt) {
      // Er han rulla langt ned i gapet, lyt lina han las koma fram att.
      var burte = n.rift.getBoundingClientRect().top - toppline(n) - 140;
      if (burte < -100) move(burte, mjuk(), n);
    }
    if (snøgt || !mjuk()) { rydd(n); return true; }
    fullfør();
    gaar = n;
    n.boks.classList.remove("open");
    var ferdig = function (e) {
      if (e && (e.target !== n.maske ||
          e.propertyName !== "grid-template-rows")) return;
      n.boks.removeEventListener("transitionend", ferdig);
      if (gaar === n) fullfør();
    };
    n.boks.addEventListener("transitionend", ferdig);
    n.timar = setTimeout(function () { if (gaar === n) fullfør(); },
      TID + 80);
    return true;
  }

  // Ei side som kjem attende fraa historia, kann ha ei rift i seg.
  function ryddGamle() {
    document.querySelectorAll(".rift, .riftkopi").forEach(function (e) {
      e.remove();
    });
    document.querySelectorAll(".riven").forEach(function (a) {
      a.classList.remove("riven");
    });
    document.querySelectorAll("[data-rift-stil]").forEach(function (b) {
      var s = b.dataset.riftStil;
      if (s) b.setAttribute("style", s); else b.removeAttribute("style");
      delete b.dataset.riftStil;
    });
  }

  document.addEventListener("click", function (e) {
    if (e.target.closest(".rift-att")) lukk();
  });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && no) lukk();
  });
  // A site may have a class «rift» of its own.
  if (document.querySelector(".ark-flate")) ryddGamle();

  window.Rift = {
    opne: opne,
    lukk: lukk,
    original: tilOriginal,
    syner: syner,
    grew: grew,
    open: function () { return !!no; },
    // rull er kvar sida stend naar opningi hev rulla seg til ro.
    rull: function () { return no && no.skuv ? no.rullTil : scrollY; },
    eigar: function () { return no ? no.eigar : ""; }
  };
})();
