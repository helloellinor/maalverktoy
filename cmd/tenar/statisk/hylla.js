// Biblioteksida: eit val byter ut hyllone utan at sida blinkar eller
// rullar, og leitefeltet leitar medan ein skriv. Kvar vising er ei
// vanleg adressa, so alt verkar utan dette skriptet òg. Registeret
// fylgjer hylla ein er ved.
(function () {
  "use strict";

  var grunnMerke = document.querySelector('meta[name="grunn"]');
  var GRUNN = grunnMerke ? grunnMerke.content : "";
  var BITAR = ["her", "teljing", "index", "samling"];
  var leit = document.getElementById("leit"), felt = leit.elements.q;
  var nr = 0, timar;

  // byt hentar visingi og set henne inn. Registeret stend der det var
  // rulla, og det ein trykte paa, held fokus.
  function byt(adr, historie) {
    var min = ++nr;
    return fetch(adr).then(function (r) {
      if (!r.ok || r.redirected) throw new Error(r.status);
      return r.text();
    }).then(function (html) {
      if (min !== nr) return;
      var ny = new DOMParser().parseFromString(html, "text/html");
      var fokus = merke(document.activeElement);
      BITAR.forEach(function (id) {
        document.getElementById(id).replaceWith(ny.getElementById(id));
      });
      if (fokus) {
        var l = Array.prototype.find.call(
          document.querySelectorAll("[data-byt]"),
          function (a) { return merke(a) === fokus; });
        if (l) l.focus({ preventScroll: true });
      }
      if (historie === "ny") history.pushState(null, "", adr);
      else if (historie) history.replaceState(null, "", adr);
      modes();
      lean();
      here = "";
      follow();
    }).catch(function () { if (min === nr) location.href = adr; });
  }

  // merke kjenner att ei lenkje etter byttet, naar adressa er ei onnor.
  function merke(a) {
    if (!a || !a.matches || !a.matches("[data-byt]")) return "";
    var u = a.closest("[id]");
    return (u ? u.id : "") + "|" + (a.dataset.sort || a.dataset.vis ||
      a.dataset.by || (a.querySelector("span") || a).textContent);
  }

  // ---- Registeret -----------------------------------------------------

  var rail = document.getElementById("rail");
  var pull = document.getElementById("pull");
  var here = "", still = 0;

  // mark set det raude bandet ved hylla id, og namnet paa knappen.
  function mark(id) {
    var list = document.getElementById("shelf-list");
    var a = list.querySelector('a[href="#' + id + '"]');
    if (!a || id === here) return;
    here = id;
    list.querySelectorAll("[aria-current]").forEach(function (x) {
      x.removeAttribute("aria-current");
    });
    a.setAttribute("aria-current", "true");
    pull.textContent = a.querySelector("span").textContent;
    var top = a.offsetTop - list.offsetTop;
    if (top < list.scrollTop ||
        top + a.offsetHeight > list.scrollTop + list.clientHeight) {
      list.scrollTop = top - list.clientHeight / 2;
    }
  }

  // follow finn hylla ein er ved: den siste som byrjar yver ei line eit
  // stykke nede paa skjermen. Mot botnen sig lina heilt ned, so dei
  // siste hyllone kjem med.
  function follow() {
    var all = document.querySelectorAll(".shelf");
    if (!all.length) {
      var on = document.querySelector("#shelf-list [aria-current] span") ||
        document.querySelector("#by [aria-current]");
      pull.textContent = on ? on.textContent : "";
      return;
    }
    if (Date.now() < still) return;
    var h = innerHeight;
    var rest = document.documentElement.scrollHeight - scrollY - h;
    var line = Math.max(h * 0.38, h - rest);
    var id = all[0].id, y = -Infinity;
    all.forEach(function (s) {
      var top = s.getBoundingClientRect().top;
      if (top < line && top > y + 1) { id = s.id; y = top; }
    });
    mark(id);
  }
  function open(on) {
    rail.classList.toggle("open", on);
    pull.setAttribute("aria-expanded", String(on));
  }
  addEventListener("scroll", follow, { passive: true });
  addEventListener("resize", follow);
  pull.addEventListener("click", function () {
    open(!rail.classList.contains("open"));
  });
  document.addEventListener("click", function (e) {
    if (!rail.contains(e.target) && !pull.contains(e.target)) open(false);
    var a = e.target.closest('#shelf-list a[href^="#"]');
    if (!a || e.metaKey || e.ctrlKey || e.shiftKey || e.button) return;
    e.preventDefault();
    var id = a.getAttribute("href").slice(1);
    open(false);
    mark(id);
    still = Date.now() + 900; // til rullingi er framme
    document.getElementById(id).scrollIntoView({ behavior:
      matchMedia("(prefers-reduced-motion: reduce)").matches
        ? "auto" : "smooth" });
  });
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape" || !rail.classList.contains("open")) return;
    open(false);
    pull.focus();
  });

  // ---- Den siste boki hallar seg --------------------------------------
  // Er det rom att paa rada, hallar den siste boki seg paa hi attmed. Alt
  // vert maalt fyrst og sett etterpaa, so nettlesaren reknar éin gong.

  var LEAN = 60; // so mykje rom tek ho til høgre, i pikslar
  function lean() {
    document.querySelectorAll(".leaning").forEach(function (b) {
      b.classList.remove("leaning");
    });
    Array.from(document.querySelectorAll(".ryggjer")).filter(function (r) {
      var last = r.lastElementChild, by = last.previousElementSibling;
      if (r.children.length < 5 || !by || !last.matches(".bokrygg") ||
          last.offsetWidth > 60) return false;
      var a = last.getBoundingClientRect(), b = by.getBoundingClientRect();
      return Math.abs(a.bottom - b.bottom) < 2 &&
        r.scrollWidth <= r.clientWidth &&
        r.getBoundingClientRect().right - a.right > LEAN;
    }).forEach(function (r) {
      r.lastElementChild.classList.add("leaning");
    });
  }
  addEventListener("resize", lean);
  lean();

  // ---- Drakta ----------------------------------------------------------
  // Same lageret som drakt.js og grammatikken les.

  function modes() {
    var on = document.documentElement.dataset.theme;
    document.querySelectorAll("#modes button").forEach(function (k) {
      k.setAttribute("aria-pressed", String(k.dataset.tema === on));
    });
    Sound.sync();
  }
  document.addEventListener("click", function (e) {
    var k = e.target.closest("#modes button");
    if (!k) return;
    document.documentElement.dataset.theme = k.dataset.tema;
    modes();
    try {
      var o = JSON.parse(localStorage.getItem("aasen-lesar") || "{}");
      o.tema = k.dataset.tema;
      localStorage.setItem("aasen-lesar", JSON.stringify(o));
    } catch (err) { /* utan lager gjeld det berre no */ }
  });
  modes();
  follow();

  // ---- Referansebøyingi (inflection.go) --------------------------------

  var forms = document.getElementById("inflection");
  var said = forms.querySelector("[role=status]");
  document.addEventListener("click", function (e) {
    if (e.target.closest("#inflection-open")) {
      said.textContent = "";
      forms.showModal();
      // Telefonen kann hava valt noko sidan sida vart teikna.
      var turn = saving;
      fetch(GRUNN + "/api/v1/inflection").then(function (r) {
        if (r.ok) return r.json();
      }).then(function (o) {
        if (o && turn === saving) showForms(o.chosen);
      }).catch(function () {});
    }
  });
  // show set merket paa det tenaren segjer er valt.
  function showForms(chosen) {
    forms.querySelectorAll("[data-inflection]").forEach(function (s) {
      var marks = chosen[s.dataset.inflection];
      s.querySelectorAll("button").forEach(function (k) {
        k.setAttribute("aria-pressed", String(marks.indexOf(k.value) >= 0));
      });
    });
  }
  function chosenForms() {
    var want = {};
    forms.querySelectorAll("[data-inflection]").forEach(function (s) {
      want[s.dataset.inflection] = Array.from(
        s.querySelectorAll('[aria-pressed="true"]'),
        function (k) { return k.value; });
    });
    return want;
  }
  var saving = 0;
  forms.addEventListener("click", function (e) {
    var k = e.target.closest("button");
    if (e.target === forms) { // attum arket, eller kanten av det
      var r = forms.getBoundingClientRect();
      if (e.clientX < r.left || e.clientX > r.right ||
        e.clientY < r.top || e.clientY > r.bottom) forms.close();
      return;
    }
    if (!k) return;
    if (k.hasAttribute("data-close")) { forms.close(); return; }
    if (k.getAttribute("aria-pressed") === "true") return;
    var before = chosenForms(), turn = ++saving;
    k.parentNode.querySelectorAll("button").forEach(function (o) {
      o.setAttribute("aria-pressed", String(o === k));
    });
    said.textContent = "";
    // berre det eine maalet: det andre skal ikkje faa ny tid
    var l = k.closest("[data-inflection]").dataset.inflection, want = {};
    want[l] = chosenForms()[l];
    fetch(GRUNN + "/api/v1/inflection", { method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(want) }).then(function (r) {
      if (!r.ok) throw new Error(r.status);
      return r.json();
    }).then(function (o) {
      if (turn === saving) showForms(o.chosen);
    }).catch(function () {
      if (turn !== saving) return;
      showForms(before);
      said.textContent = "Vart ikkje lagra.";
    });
  });

  // ---- Vali ------------------------------------------------------------

  document.addEventListener("click", function (e) {
    var a = e.target.closest("[data-byt]");
    if (!a || e.metaKey || e.ctrlKey || e.shiftKey || e.button) return;
    e.preventDefault();
    clearTimeout(timar);
    var q = new URL(a.href).searchParams;
    felt.value = q.get("q") || "";
    byt(a.href, "ny");
    if (a.dataset.sort || a.dataset.vis || a.dataset.by) {
      var view = new URLSearchParams();
      ["by", "sort", "vis"].forEach(function (n) { view.set(n, q.get(n)); });
      fetch(GRUNN + "/hylla", { method: "POST", body: view })
        .catch(function () {});
    }
  });

  function adresse() {
    var q = new URLSearchParams(new FormData(leit));
    Array.from(q.keys()).forEach(function (n) {
      if (!q.get(n)) q.delete(n);
    });
    return leit.action + "?" + q;
  }
  felt.addEventListener("input", function () {
    clearTimeout(timar);
    timar = setTimeout(function () { byt(adresse(), "same"); }, 120);
  });
  leit.addEventListener("submit", function (e) {
    e.preventDefault();
    clearTimeout(timar);
    byt(adresse(), "same");
  });
  addEventListener("popstate", function () {
    felt.value = new URLSearchParams(location.search).get("q") || "";
    byt(location.href);
  });
  // Skraastreken gjeng til leitefeltet, som i dei fleste bibliotek.
  document.addEventListener("keydown", function (e) {
    if (e.key !== "/" || e.target.closest("input")) return;
    e.preventDefault();
    felt.focus();
  });

  // Attende-knappen kann henta sida or minnet med gamle bokmerke.
  addEventListener("pageshow", function (e) {
    if (e.persisted) location.reload();
  });
})();
