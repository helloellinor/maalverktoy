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
(function () {
  "use strict";

  var TID = 340;      // same som --riftetid
  var INNRYKK = 14;   // minste luft fraa arkkanten til innhaldet
  var still = matchMedia("(prefers-reduced-motion: reduce)");
  function mjuk() { return !still.matches; }
  var no = null;      // den opne rifta
  var gaar = null;    // ei rift som er i ferd med aa lata seg att

  function stong() { return document.querySelector(".topp, .hylletopp"); }
  function toppline() {
    var s = stong();
    return s ? Math.max(0, s.getBoundingClientRect().bottom) : 0;
  }

  // move rullar sida for lesaren. «jump» segjer at det ikkje er han sjølv
  // som gjer det (plass.js).
  function move(top, smooth) {
    document.dispatchEvent(new Event("jump"));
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
      if (blokk.id && !blokk.dataset.b) kopi.dataset.b = blokk.id;
      // data-of er id-en i originalen, til merki (highlights.js).
      [kopi].concat(Array.from(kopi.querySelectorAll("[id]")))
        .forEach(function (n) {
          if (n.id) n.dataset.of = n.id;
          n.removeAttribute("id");
        });
      kopi.classList.remove("landa");
      kopi.classList.add("riftkopi");
      kopi.setAttribute("aria-hidden", "true");
      // Innrykk og toppmarg kann koma av syskenet fyre; kopien har eit
      // anna sysken, so han fær dei same verdiane beinveges.
      kopi.style.textIndent = bs.textIndent;
      var vidt = "-100vw";
      blokk.style.clipPath = "polygon(" + vidt + " -100vh, 200vw -100vh, " +
        "200vw " + c + "px, " + vidt + " " + c + "px)";
      kopi.style.clipPath = "polygon(" + vidt + " " + c + "px, 200vw " + c +
        "px, 200vw 200vh, " + vidt + " 200vh)";
      blokk.parentNode.insertBefore(rift, blokk.nextSibling);
      rift.parentNode.insertBefore(kopi, rift.nextSibling);
      // Rett geometrien med maaling i staden for aa rekne paa gap og
      // margar: rifta skal byrja ved snittet, kopien skal liggja beint
      // oppaa originalen naar rifta er att.
      blokk.style.marginBottom = px(parseFloat(bs.marginBottom) - (h - c));
      kopi.style.marginTop = px(-c);
      for (var i = 0; i < 3; i++) {
        var d1 = br.top + c - rift.getBoundingClientRect().top;
        if (Math.abs(d1) > 0.5) {
          blokk.style.marginBottom = px(parseFloat(blokk.style.marginBottom) +
            d1);
        }
        var d2 = blokk.getBoundingClientRect().top -
          kopi.getBoundingClientRect().top;
        if (Math.abs(d2) > 0.5) {
          kopi.style.marginTop = px(parseFloat(kopi.style.marginTop) + d2);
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
        sist.style.marginBottom = px(m + d3);
      }
    }

    // Gapet gjeng tvers over heile arket; innhaldet i det stend i lodd
    // med satsen.
    var ar = ark.getBoundingClientRect();
    var rl = rift.getBoundingClientRect();
    var ml = parseFloat(getComputedStyle(rift).marginLeft);
    rift.style.width = px(ar.width);
    rift.style.maxWidth = "none";
    rift.style.marginLeft = px(ml + (ar.left - rl.left));
    rift.style.marginRight = "0";
    rl = rift.getBoundingClientRect();
    var br2 = blokk.getBoundingClientRect();
    innhald.style.paddingLeft = px(Math.max(INNRYKK, br2.left - rl.left));
    var hogre = px(Math.max(INNRYKK, rl.right - br2.right));
    innhald.style.paddingRight = n.att.style.right = hogre;
    n.kopi = kopi;
    n.snitt = c;
    // Kode kann vera rulla til sides; dei tvo halvone fylgjest aat.
    if (kopi && blokk.scrollWidth > blokk.clientWidth) {
      kopi.scrollLeft = blokk.scrollLeft;
      [[blokk, kopi], [kopi, blokk]].forEach(function (p) {
        p[0].addEventListener("scroll", function () {
          if (p[1].isConnected) p[1].scrollLeft = p[0].scrollLeft;
        });
      });
    }
  }

  // leggOm tek rifta ut og legg henne paa nytt: med ei onnor breidd hev
  // baade linone og arket flutt seg.
  function leggOm(n) {
    var maske = n.rift.querySelector(".riftmaske");
    n.ark.classList.remove("riven");
    if (n.kopi) n.kopi.remove();
    n.rift.remove();
    if (n.stil === null) n.blokk.removeAttribute("style");
    else n.blokk.setAttribute("style", n.stil);
    n.rift.classList.remove("open");
    n.rift.removeAttribute("style");
    maske.style.transition = "none";
    legg(n);
    n.rift.classList.add("open");
    skjer(n);
    void n.rift.offsetHeight;
    maske.style.transition = "";
    n.skuv = 0;
    seg();
  }

  // ---- Opne ---------------------------------------------------------
  //   anker: { range } | { el } | { punkt: true }
  //   fyll(innhald): legg innhaldet inn
  //   val: { vedLukk, eigar }
  function opne(anker, fyll, val) {
    val = val || {};
    var range = anker.range ? tilOriginal(anker.range) : null;
    if (anker.el && no && no.kopi && no.kopi.contains(anker.el)) {
      var s0 = sti(no.kopi, anker.el);
      if (s0) anker = { el: fylg(no.blokk, s0) };
    }
    lukk(true);
    fullfør();

    var el, y;
    if (range) {
      el = range.startContainer.nodeType === 1 ? range.startContainer
        : range.startContainer.parentElement;
      y = underLina(range);
    } else if (anker.el) {
      el = anker.el;
      y = botn(el);
    }
    var ark = arkAv(el) ||
      document.querySelector(".ark-flate");
    if (!ark) return null;
    if (anker.punkt) {
      var p = punktAnker(ark);
      if (!p) return null;
      el = p.el; y = p.y;
    }
    var blokk = eininga(el, ark);
    if (!blokk) return null;

    var rift = document.createElement("div");
    rift.className = "rift";
    // Arket kann vera dansk; rifta er nynorsk, so skjermlesaren les
    // henne med rett uttale.
    rift.lang = "nn";
    rift.innerHTML = ["over", "under"].map(function (d) {
      return '<div class="riftperm ' + d + '"></div>' +
        '<div class="riftstykke papir ' + d + '"></div>' +
        '<div class="riftstykke papir framsida ' + d + '"></div>';
    }).join("") + '<div class="riftmaske"><div class="riftpakke">' +
      '<div class="riftinnhald"></div></div></div>';
    var pakke = rift.lastChild.firstChild, innhald = pakke.firstChild;
    var att = document.createElement("button");
    att.type = "button";
    att.className = "rift-att";
    att.setAttribute("aria-label", "Lat att");
    // Krossen er teikna (stil.css), so han stend midt i ringen. Skinna
    // rekk heile gapet, so knappen fylgjer med naar det er høgt.
    var skinna = document.createElement("div");
    skinna.className = "rift-rail";
    skinna.appendChild(att);
    pakke.appendChild(skinna);

    var stil = blokk.getAttribute("style");
    no = {
      rift: rift, innhald: innhald, att: skinna, kopi: null, blokk: blokk,
      stil: stil, ark: ark, y: y, vedLukk: val.vedLukk,
      eigar: val.eigar || "", skuv: 0, rullTil: 0, snitt: 0
    };
    legg(no);
    var line = y();
    blokk.dataset.riftStil = stil === null ? "" : stil;
    document.documentElement.style.overflowAnchor = "none";

    fyll(innhald);
    skjer(no);

    void rift.offsetHeight;
    rift.classList.add("open");

    // Ber det ikkje, rull ein gong, mjukt, so heile opninga syner. Aldri
    // so langt at lina du trykte paa kjem under stonga.
    var hoeg = innhald.offsetHeight;
    var over = rift.getBoundingClientRect().top + hoeg + 16 - innerHeight;
    var maks = (line - 40) - toppline() - 12;
    var s = Math.round(Math.min(over, maks));
    if (s > 0) {
      no.skuv = s;
      no.rullTil = Math.round(scrollY + s);
      move(s, mjuk());
    }
    seg();
    return { innhald: innhald, range: range, rift: rift,
      el: anker.el || null };
  }

  // seg: kopien er komen eller faren, og merki lyt teiknast paa nytt.
  function seg() { document.dispatchEvent(new Event("rift")); }

  // skjer maaler dei to stykki og legg arket sitt eige stoff av.
  function skjer(n) {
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
    n.ark.classList.remove("riven");
    if (n.rift.parentNode) n.rift.remove();
    if (n.kopi && n.kopi.parentNode) n.kopi.remove();
    if (n.stil === null) n.blokk.removeAttribute("style");
    else n.blokk.setAttribute("style", n.stil);
    delete n.blokk.dataset.riftStil;
    document.documentElement.style.overflowAnchor = "";
    if (n.vedLukk) n.vedLukk();
    seg();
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
      move(-n.skuv, !snøgt && mjuk());
    } else if (!snøgt) {
      // Er han rulla langt ned i gapet, lyt lina han las koma fram att.
      var burte = n.rift.getBoundingClientRect().top - toppline() - 140;
      if (burte < -100) move(burte, mjuk());
    }
    if (snøgt || !mjuk()) { rydd(n); return true; }
    fullfør();
    gaar = n;
    n.rift.classList.remove("open");
    var ferdig = function (e) {
      if (e && (e.target !== n.rift.lastChild ||
          e.propertyName !== "grid-template-rows")) return;
      n.rift.removeEventListener("transitionend", ferdig);
      if (gaar === n) fullfør();
    };
    n.rift.addEventListener("transitionend", ferdig);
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
  ryddGamle();

  window.Rift = {
    opne: opne,
    lukk: lukk,
    original: tilOriginal,
    syner: syner,
    open: function () { return !!no; },
    // rull er kvar sida stend naar opningi hev rulla seg til ro.
    rull: function () { return no && no.skuv ? no.rullTil : scrollY; },
    eigar: function () { return no ? no.eigar : ""; }
  };
})();
