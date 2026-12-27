// Reading Old Norse aloud. The page stays as it is until something is
// tapped: a word (the tile comes through bibliotek.js), the number of a
// stanza, or «Lydar» in the top bar.
(function () {
  "use strict";

  var base = document.querySelector('meta[name="grunn"]');
  function url(path) { return (base ? base.content : "") + path; }

  // ---- A letter and its rule, in the tile, the key and the card -----
  function choose(bit) {
    var box = bit.closest(".sounds");
    box.querySelectorAll(".soundbit").forEach(function (b) {
      b.setAttribute("aria-pressed", String(b === bit));
    });
    var rule = box.querySelector(".soundrule");
    rule.children[0].textContent = bit.dataset.letters;
    rule.children[1].textContent = "[" + bit.dataset.ipa + "]";
    rule.children[2].textContent = bit.dataset.rule;
    var card = box.querySelector('[data-sound-card=""]');
    if (card) {
      card.disabled = !("card" in bit.dataset);
      card.classList.remove("lagra");
    }
  }

  // ---- Cards --------------------------------------------------------
  // A card comes ready made from the server, as the event that adds it
  // to the log (SPEC.md). Offline.js sends it, now or when there is a
  // network again.
  function add(button, card) {
    button.disabled = true;
    button.classList.add("lagra");
    window.Fraakopla.hending(card).then(function (progress) {
      if (progress) showDue(progress.forfalne);
    });
  }

  function showDue(n) {
    var link = document.querySelector(".kortlenkje");
    if (!link || !n) return;
    var due = link.querySelector(".forfalne");
    if (!due) {
      due = document.createElement("span");
      due.className = "forfalne";
      link.append(" ", due);
    }
    due.textContent = n;
  }

  document.addEventListener("click", function (e) {
    var bit = e.target.closest(".soundbit");
    if (bit) { choose(bit); return; }
    var make = e.target.closest("[data-sound-card]");
    if (make) {
      var box = make.closest(".sounds");
      var on = box.querySelector('.soundbit[aria-pressed="true"]');
      var card = JSON.parse(make.dataset.soundCard || on.dataset.card);
      card.part = "a" + (+sheet.dataset.del + 1);
      card.block = make.closest(".flis").dataset.blokk;
      add(make, card);
      return;
    }
    // The card you judge yourself: look only after you have spoken.
    var reveal = e.target.closest("[data-reveal]");
    if (reveal) {
      var asked = reveal.closest(".sporsmaal");
      var hidden = asked.querySelector("template");
      var gap = asked.querySelector(".hol"); // a hidden passage
      if (gap) {
        gap.textContent = gap.dataset.ord;
        gap.classList.add("turned");
      }
      reveal.closest(".val").replaceWith(hidden.content);
      hidden.remove();
    }
  });

  var sheet = document.querySelector(".stykkeark.tvimaalt");
  var pairs = sheet ? Array.prototype.slice.call(
    sheet.querySelectorAll(".strofepar")) : [];
  var norse = '.side[lang="non"]';
  if (!pairs.length || !sheet.querySelector(norse)) return;

  // ---- The key ------------------------------------------------------
  var key = document.createElement("button");
  key.type = "button";
  key.className = "knapp keybutton";
  key.textContent = "Lydar";
  key.setAttribute("aria-pressed", "false");
  // Paa telefonen treng ryggen rommet, og knappen stend i lista under.
  var narrow = matchMedia("(max-width: 700px)");
  function putKey() {
    if (narrow.matches) document.querySelector(".contents .knapperad")
      .append(key);
    else document.querySelector(".hylletopp .kortlenkje").before(key);
  }
  narrow.addEventListener("change", putKey);
  putKey();
  key.addEventListener("click", function () {
    document.getElementById("spine").open = false;
    if (window.Rift.eigar() === "lydar") {
      key.setAttribute("aria-pressed", "false");
      window.Rift.lukk();
      return;
    }
    fetch(url("/sound/key?bok=" +
      encodeURIComponent(sheet.dataset.bok))).then(function (r) {
      if (!r.ok) throw new Error(r.status);
      return r.text();
    }).then(function (html) {
      var open = window.Rift.opne({ punkt: true }, function (inside) {
        inside.innerHTML = html;
      }, { eigar: "lydar", vedLukk: function () {
        key.setAttribute("aria-pressed", "false");
      } });
      if (open) key.setAttribute("aria-pressed", "true");
    }).catch(function () {});
  });

  // ---- Beats and stave rhyme ----------------------------------------
  // The marks lie in a layer of their own over the text, so the words
  // stay whole: tapping one still looks it up. The rhyming letters are
  // coloured with CSS Custom Highlight where the browser has it.
  var shown = new Map(); // stanza -> its marks
  var rhyme = window.CSS && CSS.highlights && window.Highlight
    ? new Highlight() : null;
  if (rhyme) CSS.highlights.set("stave", rhyme);

  function rangeIn(line, from, to) {
    var walk = document.createTreeWalker(line, NodeFilter.SHOW_TEXT);
    var range = document.createRange(), at = 0, n, begun = false;
    while ((n = walk.nextNode())) {
      if (!begun && from < at + n.length) {
        range.setStart(n, from - at);
        begun = true;
      }
      if (begun && to <= at + n.length) {
        range.setEnd(n, to - at);
        return range;
      }
      at += n.length;
    }
    return null;
  }

  function mark(layer, cls, box, side) {
    var m = document.createElement("i");
    m.className = cls;
    m.style.left = (box.left - side.left) + "px";
    m.style.top = (box.bottom - side.top) + "px";
    m.style.width = box.width + "px";
    layer.appendChild(m);
  }

  function draw(pair) {
    var s = shown.get(pair), side = pair.querySelector(norse);
    s.layer.textContent = "";
    s.ranges.forEach(function (r) { if (rhyme) rhyme.delete(r); });
    s.ranges = [];
    var box = side.getBoundingClientRect();
    if (!box.width) return;
    var lines = side.querySelectorAll(".vers");
    s.beats.forEach(function (beats, i) {
      (beats || []).forEach(function (b) {
        var r = rangeIn(lines[i], b.Start, b.End);
        if (r) mark(s.layer, "beat", r.getBoundingClientRect(), box);
        if (b.StaveEnd <= b.StaveStart) return;
        r = rangeIn(lines[i], b.StaveStart, b.StaveEnd);
        if (!r) return;
        mark(s.layer, "stave", r.getBoundingClientRect(), box);
        s.ranges.push(r);
        if (rhyme) rhyme.add(r);
      });
    });
  }

  function hide(pair) {
    var s = shown.get(pair);
    s.watch.disconnect();
    s.ranges.forEach(function (r) { if (rhyme) rhyme.delete(r); });
    s.layer.remove();
    s.card.remove();
    shown.delete(pair);
  }

  function place(i) {
    return { bok: sheet.dataset.bok, del: sheet.dataset.del, i: i };
  }

  function show(pair, i, number) {
    fetch(url("/sound/stanza?" + new URLSearchParams(place(i))))
      .then(function (r) {
        if (!r.ok) throw new Error(r.status);
        return r.json();
      }).then(function (marks) {
        if (number.getAttribute("aria-pressed") !== "true" ||
            shown.has(pair)) return;
        var side = pair.querySelector(norse);
        var layer = document.createElement("span");
        layer.className = "beats";
        layer.setAttribute("aria-hidden", "true");
        var card = document.createElement("button");
        card.type = "button";
        card.className = "stavecard";
        card.lang = "nn";
        card.textContent = "Kort av stavrimet";
        card.hidden = !marks.cards.length && !marks.made;
        card.disabled = !marks.cards.length;
        card.classList.toggle("lagra", card.disabled);
        card.dataset.i = i;
        side.append(card, layer);
        var watch = new ResizeObserver(function () { draw(pair); });
        shown.set(pair, { beats: marks.beats, cards: marks.cards,
          layer: layer, card: card, ranges: [], watch: watch });
        watch.observe(side); // draws at once, and when the page turns
      }).catch(function () {
        number.setAttribute("aria-pressed", "false");
      });
  }

  // Under an open rift the reader sees a copy of the stanza (rift.js),
  // and a copy has no listeners: so this one sits on the document.
  document.addEventListener("click", function (e) {
    var seen = e.target.closest(".stavecard");
    var s = seen && shown.get(pairs[seen.dataset.i]);
    if (!s || !s.cards.length) return;
    add(s.card, s.cards.shift());
    s.card.disabled = !s.cards.length;
  });

  pairs.forEach(function (pair, i) {
    var old = pair.querySelector(".nr");
    var number = document.createElement("button");
    number.type = "button";
    number.className = "nr i-tekst";
    number.textContent = old.textContent;
    number.setAttribute("aria-pressed", "false");
    number.setAttribute("aria-label",
      "Slag og stavrim i strofe " + old.textContent);
    old.replaceWith(number);
    number.addEventListener("click", function () {
      var on = number.getAttribute("aria-pressed") !== "true";
      if (window.Rift.open()) window.Rift.lukk(true);
      number.setAttribute("aria-pressed", String(on));
      if (on) show(pair, i, number);
      else if (shown.has(pair)) hide(pair);
    });
  });
})();
