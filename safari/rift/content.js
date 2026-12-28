// Double-click a word on any page: the rift opens under the line, with
// the card in it. Where no clean cut is, the card lies along the bottom
// of the window.
//
// The card is a page of the extension in a frame, in a closed shadow
// root, so the site can neither dress it nor read it. What is looked up
// goes through the extension (background.js) and never through the site:
// not as a message in the window, and not in the frame's address.
(function () {
  "use strict";

  if (!/^(text\/html|application\/xhtml\+xml)$/.test(document.contentType)) {
    return; // a picture, a PDF, a file of text
  }

  var WORD = /[\p{L}\p{M}\u00AD]+(?:[-'\u2019][\p{L}\p{M}\u00AD]+)*/gu;
  var now = null;    // { id, word, lang, frame, inside, host, moved }

  // wordAt is the word where the selection starts. A selection may take a
  // space with it, or stop at a hyphen. On the right half of a word of one
  // letter, as «å», Safari selects only the space after it.
  function wordAt(selection) {
    if (!selection || !selection.rangeCount) return null;
    var range = selection.getRangeAt(0), node = range.startContainer;
    var at = range.startOffset;
    if (node.nodeType !== 3) return null;
    var blank = !String(selection).trim();
    if (!blank && at === node.data.length && range.endContainer.nodeType === 3 &&
        range.endContainer !== node) {
      node = range.endContainer;
      at = 0;
    }
    WORD.lastIndex = 0;
    for (var m; (m = WORD.exec(node.data)); ) {
      if (m.index + m[0].length < at + !blank) continue;
      if (m.index > at + 1 || blank && m.index >= at) return null;
      var word = document.createRange();
      word.setStart(node, m.index);
      word.setEnd(node, m.index + m[0].length);
      return { range: word, text: m[0].replace(/\u00AD/g, "")
        .normalize("NFC") };
    }
    return null;
  }

  // langAt is the language the page says it is in. Says it nothing, or only
  // «no», the text round the word decides (language.js).
  function langAt(node) {
    var el = node.parentElement && node.parentElement.closest("[lang]");
    var lang = (el ? el.lang : "").toLowerCase().split(/[-_]/)[0];
    if (lang === "no") return RiftLanguage.near(node, ["nb", "nn"]) || "nb";
    if (/^(|und|mul|zxx)$/.test(lang)) return RiftLanguage.near(node);
    return lang;
  }

  // put is the frame, and the plain card if the site keeps the frame out.
  function put(inside) {
    var q = now, frame = document.createElement("iframe");
    q.frame = frame;
    q.inside = inside;
    frame.title = "Rift";
    frame.src = browser.runtime.getURL("gap.html") + "#" + q.id;
    inside.appendChild(frame);
    q.wait = setTimeout(function () {
      if (now !== q) return;
      q.frame = null;
      frame.remove();
      var div = document.createElement("div");
      inside.appendChild(div);
      RiftPlain.fill(inside.getRootNode(), div, q, grew,
        function () { return now === q; });
    }, 2500);
  }

  function grew() {
    if (now && !now.host) Rift.grew(now.moved);
  }

  function shut(quick) {
    if (!now) return;
    if (!now.host) { Rift.lukk(quick); return; }
    now.host.remove();
    gone();
  }
  function gone() {
    if (now) clearTimeout(now.wait);
    now = null;
  }

  function drawer() {
    var box = document.createElement("div"), att =
      document.createElement("button"), inside = document.createElement("div");
    box.className = "drawer";
    inside.className = "inside";
    att.type = "button";
    att.className = "rift-att";
    att.setAttribute("aria-label", "Lat att");
    att.addEventListener("click", function () { shut(); });
    inside.append(att);
    box.append(inside);
    now.host = RiftSheet.drawer(box);
    document.documentElement.appendChild(now.host);
    put(inside);
  }

  function open(word) {
    // A word below the cut stands in the copy, which goes when the rift
    // is shut.
    var range = Rift.original(word.range);
    shut(true);
    var q = { id: crypto.randomUUID(), word: word.text,
      lang: langAt(range.startContainer), frame: null, inside: null,
      host: null, moved: false, wait: 0 };
    now = q;
    var r = Rift.opne({ range: range }, put,
      { page: RiftSheet, eigar: "ord",
        vedLukk: function () { if (now === q) gone(); } });
    if (!r) drawer();
  }

  document.addEventListener("dblclick", function (e) {
    if (!e.isTrusted) return; // a script on the page, and not a reader
    var t = e.composedPath()[0];
    if (t.closest && t.closest("input, textarea, select, button, " +
      "[contenteditable]:not([contenteditable='false'])")) return;
    var word = wordAt(getSelection());
    if (word) open(word);
  }, true);

  // Has the reader moved the page, the card does not move it again.
  ["wheel", "touchmove"].forEach(function (kind) {
    addEventListener(kind, function () { if (now) now.moved = true; },
      { passive: true, capture: true });
  });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && now && now.host) shut();
  });

  // From the frame, by way of the background.
  browser.runtime.onMessage.addListener(function (m, sender, answer) {
    if (!now || m.id !== now.id) return;
    if (m.what === "card") {
      clearTimeout(now.wait);
      answer({ word: now.word, lang: now.lang });
    } else if (m.what === "height" && now.frame) {
      now.frame.style.height = Math.ceil(m.height) + "px";
      grew();
    } else if (m.what === "shut") shut();
  });
})();
