// Where the rift can open on a page that was not made for it. rift.js
// makes the cut; this finds the block to cut and how wide the gap is,
// and says no where the cut would not be clean. A no costs nothing: the
// answer then lies along the bottom of the window (content.js).
//
// Nothing here is a list of sites. The page is measured before the cut,
// with the cut made, and with the gap held open for a moment. All of it
// is done before the browser draws, so nobody sees it.
(function () {
  "use strict";

  var NARROW = 300;   // px; a card needs this much
  var TRIAL = 320;    // px; the gap held open while the page is measured
  var AIR = 28;       // px on each side of the text column
  var BIG = 600;      // elements; a larger block is not copied

  // Menus, feeds, and what one writes in.
  var NEVER = "nav, menu, button, select, textarea, input, dialog, " +
    "marquee, [contenteditable]:not([contenteditable='false']), " +
    "[role=navigation], [role=menu], [role=menubar], [role=listbox], " +
    "[role=tablist], [role=toolbar], [role=dialog], [role=feed]";
  // A copy of these would load, play or be filled in a second time.
  var ALIVE = "iframe, video, audio, canvas, object, embed, form, input, " +
    "select, textarea, script";
  var PICTURE = "img, svg, picture, hr";

  function css(el) { return getComputedStyle(el); }
  function box(el) { return el.getBoundingClientRect(); }
  function near(a, b) { return Math.abs(a - b) <= 1; }

  function seen(el) {
    return !el.checkVisibility || el.checkVisibility(
      { opacityProperty: true, visibilityProperty: true });
  }

  // lines are the boxes of the text in el, one for each piece of a line.
  function lines(el) {
    var walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    var range = document.createRange(), all = [], t;
    while ((t = walk.nextNode())) {
      if (!t.data.trim()) continue;
      range.selectNodeContents(t);
      Array.prototype.push.apply(all, Array.from(range.getClientRects())
        .filter(function (r) { return r.width > 1 && r.height > 1; }));
    }
    return all;
  }

  function pictures(el) {
    return Array.from(el.querySelectorAll(PICTURE)).map(box)
      .filter(function (r) { return r.width > 1 && r.height > 1; });
  }

  // under is the cut (y in the window) below the line the word is on: half
  // way to the next line, but never far down in an empty space.
  function under(range, block) {
    var all = range.getClientRects();
    var word = all[all.length - 1];
    if (!word) return null;
    var middle = (word.top + word.bottom) / 2;
    var foot = word.bottom, next = Infinity;
    lines(block).forEach(function (r) {
      var m = (r.top + r.bottom) / 2;
      if (Math.abs(m - middle) < word.height * 0.55) {
        foot = Math.max(foot, r.bottom);
      } else if (m > middle) next = Math.min(next, r.top);
    });
    pictures(block).forEach(function (r) {
      if (r.top > middle) next = Math.min(next, r.top);
    });
    if (next === Infinity) return box(block).bottom;
    return Math.min((foot + next) / 2, foot + 12);
  }

  // clean: nothing in the block lies across the cut. The boxes of two
  // lines may overlap a little when they are set close.
  function clean(block, y) {
    return lines(block).every(function (r) {
      return r.top > y - r.height * 0.3 || r.bottom < y + r.height * 0.3;
    }) && pictures(block).every(function (r) {
      return r.height < 12 || r.top > y - 3 || r.bottom < y + 3;
    });
  }

  function isBlock(s) {
    return /^(block|flow-root|list-item|flex|grid|table)$/.test(s.display);
  }
  // holdsBlocks: a new child between two others lies on a line of its own.
  function holdsBlocks(s) {
    return /^(block|flow-root|list-item|table-cell)$/.test(s.display) ||
      s.display === "flex" && s.flexDirection === "column";
  }
  function inFlow(s) {
    return s.float === "none" &&
      (s.position === "static" || s.position === "relative");
  }
  function columns(s) {
    return s.columnCount !== "auto" || s.columnWidth !== "auto";
  }

  // theBlock is the smallest block round el that can be cut and has a
  // sheet that takes a gap.
  function theBlock(el) {
    for (var i = 0; el && el.parentElement && el !== document.body &&
        i < 10; i++, el = el.parentElement) {
      var s = css(el);
      if (isBlock(s) && inFlow(s) && holdsBlocks(css(el.parentElement))) {
        return el;
      }
    }
    return null;
  }

  // stands: every ancestor lets the page flow on under the gap.
  function stands(el) {
    for (; el && el !== document.documentElement; el = el.parentElement) {
      var s = css(el);
      if (s.position === "fixed" || s.position === "sticky" ||
          s.position === "absolute" || columns(s) ||
          s.writingMode !== "horizontal-tb") return false;
      if (s.display === "table-cell" && Array.from(el.parentElement.children)
        .some(function (c) { return c !== el && c.innerText.trim(); })) {
        return false; // a row of a table, and not a column of the page
      }
      if (el !== document.body && /auto|scroll/.test(s.overflowY) &&
          el.scrollHeight > el.clientHeight + 1) return false;
    }
    return true;
  }

  function find(range) {
    var node = range.startContainer;
    var el = node.nodeType === 1 ? node : node.parentElement;
    if (!el || el.closest(NEVER)) return null;
    var block = theBlock(el);
    if (!block || !stands(block) || block.matches(ALIVE) ||
        block.querySelector(ALIVE) ||
        block.getElementsByTagName("*").length > BIG) return null;
    var y = under(range, block);
    if (y === null || !clean(block, y)) return null;
    before = measure(block, null);
    return { sheet: block.parentElement, block: block,
      y: function () { return under(range, block); } };
  }

  function again(n) {
    before = measure(n.blokk, null);
    return clean(n.blokk, n.y());
  }

  // ---- With the cut made --------------------------------------------
  var before = null;

  // spill is how far each ancestor's content runs out of its bottom.
  function spill(block, last) {
    var out = [], child = last || block;
    for (var a = block.parentElement; a && a !== document.body;
      child = a, a = a.parentElement) {
      out.push(Math.max(0, box(child).bottom - box(a).bottom));
    }
    return out;
  }

  // givesWay: no box has kept its height and let the text run out over
  // what comes after it, or hidden it. A box that nothing comes after may.
  function givesWay(n) {
    var now = spill(n.blokk, n.kopi || n.rift), a = n.blokk.parentElement;
    var child = n.kopi || n.rift;
    for (var i = 0; i < now.length; i++, child = a, a = a.parentElement) {
      if (now[i] <= before.spill[i] + 1) continue;
      if (css(a).overflowY !== "visible") return false;
      var foot = box(child);
      for (var b = a; b !== document.body; b = b.parentElement) {
        for (var c = b.nextElementSibling; c; c = c.nextElementSibling) {
          var r = box(c);
          if (r.height > 2 && r.top < foot.bottom - 1 &&
              r.bottom > foot.top &&
              r.left < foot.right && r.right > foot.left && seen(c) &&
              css(c).position !== "fixed" && hasSomething(c)) return false;
        }
      }
    }
    return true;
  }

  function measure(block, last) {
    var r = box(block), after = block.nextElementSibling;
    return { top: r.top, left: r.left, width: r.width, height: r.height,
      lines: lines(block).length, after: after && box(after).top,
      spill: spill(block, last) };
  }

  // sameLines: the copy is set as the block is, line for line. A picture
  // that floats beside only the one of them breaks the lines anew.
  function sameLines(a, b, down) {
    var x = lines(a), y = lines(b);
    return x.length === y.length && x.every(function (r, i) {
      return near(r.left, y[i].left) && near(r.top + down, y[i].top) &&
        near(r.width, y[i].width);
    });
  }

  function hasSomething(el) {
    return !!el.innerText && !!el.innerText.trim() ||
      el.matches("img, svg, video, iframe, canvas") ||
      !!el.querySelector("img, svg, video, iframe, canvas");
  }

  // beside gives the boxes that stand still next to the gap. Everything
  // on the page is a sibling of the block or of one of its ancestors.
  function beside(n, top, bottom) {
    var found = [];
    function look(el) {
      if (el === n.rift || el === n.kopi || el === n.blokk) return;
      var s = css(el);
      if (s.display === "contents") {
        Array.from(el.children).forEach(look);
        return;
      }
      if (s.display === "none" || s.position === "fixed") return;
      var r = box(el);
      if (r.width < 2 || r.height < 2 || r.top >= bottom - 1 ||
          r.bottom <= top + 1) return;
      if (seen(el) && hasSomething(el)) found.push(r);
    }
    for (var a = n.blokk; a && a !== document.body; a = a.parentElement) {
      Array.from(a.parentElement.children).forEach(function (c) {
        if (c !== a) look(c);
      });
    }
    return found;
  }

  // holds is asked with the cut made and the gap shut. It holds the gap
  // open, sees that the page gives way as it should, and measures how
  // wide the gap can be.
  function holds(n) {
    var b = before, block = n.blokk, r = box(block);
    var after = (n.kopi || n.rift).nextElementSibling;
    if (!near(r.top, b.top) || !near(r.left, b.left) ||
        !near(r.width, b.width) || !near(r.height, b.height) ||
        after && !near(box(after).top, b.after) ||
        n.kopi && !sameLines(block, n.kopi, 0)) return false;

    n.rift.style.setProperty("height", TRIAL + "px", "important");
    var ok = near(box(block).top, b.top) && near(box(n.rift).height, TRIAL);
    if (n.kopi) ok = ok && sameLines(block, n.kopi, TRIAL);
    else if (after) ok = ok && near(box(after).top, b.after + TRIAL);
    ok = ok && givesWay(n);
    if (ok) n.wide = width(n);
    n.rift.style.removeProperty("height");
    return ok && !!n.wide && n.wide.width >= Math.min(NARROW,
      innerWidth * 0.8);
  }

  // width: the whole window where the text stands alone, and else the
  // column with some air, clear of what stands beside it.
  function width(n) {
    var top = b0(n), text = box(n.blokk);
    var left = 0, right = document.documentElement.clientWidth;
    for (var a = n.ark; a && a !== document.body; a = a.parentElement) {
      var s = css(a);
      if (s.overflowX !== "visible" || s.clipPath !== "none" ||
          /paint|strict|content/.test(s.contain)) {
        left = Math.max(left, box(a).left);
        right = Math.min(right, box(a).right);
      }
    }
    var others = beside(n, top, top + TRIAL);
    if (others.length) {
      left = Math.max(left, text.left - AIR);
      right = Math.min(right, text.right + AIR);
    }
    var middle = (text.left + text.right) / 2;
    for (var i = 0; i < others.length; i++) {
      var r = others[i];
      if (r.right <= middle) left = Math.max(left, r.right);
      else if (r.left >= middle) right = Math.min(right, r.left);
      else return null; // it lies over the text itself
    }
    return { left: left, width: right - left };
  }
  function b0(n) { return box(n.rift).top; }

  // host is the element in the page. The site's own style sheet reaches
  // it, so everything is said, and said «important». What is inside lies
  // in a closed shadow root, where neither its styles nor its scripts come.
  function shield(el, more) {
    var all = Object.assign({ all: "initial", display: "block" }, more);
    Object.keys(all).forEach(function (k) {
      el.style.setProperty(k, all[k], "important");
    });
    return el;
  }
  function closed(el, content) {
    var root = el.attachShadow({ mode: "closed" });
    var sheet = new CSSStyleSheet();
    sheet.replaceSync(STYLE);
    root.appendChild(content);
    root.adoptedStyleSheets = [sheet];
    // WebKit takes the sheet up only after a first layout in the page.
    // Without this one, rift.js would measure an undressed box.
    document.documentElement.appendChild(el);
    void content.offsetHeight;
    el.remove();
    return el;
  }
  // The trace of padding keeps the margins above and below the gap apart.
  // They would meet through it while it is shut, and not when it is open.
  function host(content) {
    return closed(shield(document.createElement("rift-gap"),
      { position: "relative", margin: "0px",
        "padding-top": "0.02px", "overflow-anchor": "none" }), content);
  }
  function drawer(content) {
    return closed(shield(document.createElement("rift-gap"),
      { position: "fixed", left: "0", right: "0", bottom: "0",
        "z-index": "2147483647" }), content);
  }

  // top is the bottom of a bar that lies over the page.
  function top() {
    var y = 0;
    document.elementsFromPoint(innerWidth / 2, 4).forEach(function (el) {
      for (; el && el !== document.body; el = el.parentElement) {
        var p = css(el).position, r = box(el);
        if ((p === "fixed" || p === "sticky") && r.top <= 4 &&
            r.height < innerHeight / 3) y = Math.max(y, r.bottom);
      }
    });
    return y;
  }

  // The carpet from the library (stil.css, bibliotek.css), and the shadow
  // that the two edges of the page throw on it.
  var STYLE = `
.rift, .drawer {
  --wool: #C8B596; --wool-line: #F3E9D3; --on-desk: #2A2017;
  --papir: #FBF6EB; --kant: #9C8767; --card-rule: #B4452F;
  --skugge: 60 38 14;
  --riftetid: 0.34s; --riftekurve: cubic-bezier(0.32, 0, 0.24, 1);
  --twill: linear-gradient(135deg, rgb(255 255 255 / 0.05) 25%,
      rgb(0 0 0 / 0.075) 25% 50%, rgb(255 255 255 / 0.05) 50% 75%,
      rgb(0 0 0 / 0.075) 75%) 0 0 / 6px 6px;
  color: var(--on-desk); text-align: left;
  font: 400 16px/1.45 Garamond, ui-serif, Georgia, serif;
}
@media (prefers-color-scheme: dark) {
  .rift, .drawer { --wool: #33201B; --wool-line: #1F1310;
    --on-desk: #EADFCB; --papir: #2C251A; --kant: #6B5A41;
    --skugge: 0 0 0; }
}
.riftmaske {
  display: grid; grid-template-rows: 0fr; overflow: clip;
  background: var(--twill), var(--wool);
  transition: grid-template-rows var(--riftetid) var(--riftekurve);
}
.rift.open .riftmaske { grid-template-rows: 1fr; }
.riftpakke { min-height: 0; position: relative; }
.riftpakke::before, .riftpakke::after, .drawer::before {
  content: ""; position: absolute; left: 0; right: 0; height: 14px;
  pointer-events: none;
}
.riftpakke::before {
  top: 0;
  background: linear-gradient(rgb(var(--skugge) / 0.42), transparent);
}
.riftpakke::after {
  bottom: 0;
  background: linear-gradient(transparent, rgb(var(--skugge) / 0.28));
}
.riftinnhald { padding-block: 26px; }
.rift-rail {
  position: absolute; z-index: 2; pointer-events: none;
  top: 8px; bottom: 8px; translate: 50%;
}
.rift-att {
  position: sticky; top: 14px; display: block; pointer-events: auto;
  box-sizing: border-box; width: 36px; height: 36px; padding: 0;
  border: 1px solid var(--kant); border-radius: 50%; cursor: pointer;
  background: var(--papir); color: var(--on-desk);
}
.rift-att:focus-visible { outline: 2px solid; outline-offset: 2px; }
.rift-att::before, .rift-att::after {
  content: ""; position: absolute; left: 50%; top: 50%;
  width: 14px; height: 2px; margin: -1px 0 0 -7px; border-radius: 1px;
  background: currentColor; rotate: 45deg;
}
.rift-att::after { rotate: -45deg; }
iframe {
  display: block; width: 100%; height: 150px; border: 0;
  color-scheme: light dark;
}
.drawer {
  position: relative; max-height: 60vh; overflow: auto;
  background: var(--twill), var(--wool);
  box-shadow: 0 -2px 18px rgb(var(--skugge) / 0.45);
}
.drawer .inside {
  position: relative; box-sizing: border-box; max-width: 720px;
  margin: 0 auto; padding: 26px 24px;
}
.drawer .rift-att { position: absolute; top: 8px; right: 6px; z-index: 2; }
@media (prefers-reduced-motion: reduce) {
  .riftmaske { transition: none; }
}
`;

  window.RiftSheet = { find: find, again: again, holds: holds, host: host,
    gap: function (n) { return n.wide; }, top: top, drawer: drawer };
})();
