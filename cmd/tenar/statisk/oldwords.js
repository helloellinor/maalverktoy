// «Gamle ord» (oldwords.go). The drawer is the server's: every answer is
// sent, and the page moves on when the server has saved it. If it could
// not, the page says so, and the card stays.
(function () {
  "use strict";
  const GRUNN = document.querySelector('meta[name="grunn"]').content;
  const WORDS = OLDWORDS.words;
  const BY = new Map(WORDS.map((w) => [w.word + ":" + w.id, w]));
  const $ = (id) => document.getElementById(id);
  const CLASS = { noun: "Namnord", verb: "Gjerningord",
    adjective: "Kjenneord" };
  const GENDER = { m: "hankjøn", f: "hokjøn", n: "inkjekjøn" };

  let S = OLDWORDS.state, kept = new Set(S.kept);
  let turned = false;  // a card from the drawer shows its word
  let mine = false;    // the last answer was made here: it can be undone
  let changed = 0;     // when the card was last changed
  let sending = false;
  let asked = 0;       // answers sent, so an older look comes to nothing

  // ---- The server ----------------------------------------------------

  function take(state) { S = state; kept = new Set(S.kept); }

  function trouble(at, r) {
    at.classList.add("failed");
    if (!r || r.status !== 401) {
      at.textContent = navigator.onLine ? "Ikkje lagra. Prøv att."
        : "Ikkje lagra. Du er utan nett.";
      return;
    }
    const a = document.createElement("a");
    a.href = location.href; a.textContent = "Logg inn";
    at.replaceChildren("Ikkje lagra. ", a);
  }

  function say(text) {
    for (const at of [$("said"), $("lsaid")]) {
      at.classList.remove("failed"); at.textContent = "";
    }
    $("said").textContent = text;
  }

  // send gives the new state, or null when it is not saved.
  async function send(act, word, at, button) {
    if (sending) return null;
    sending = true; asked++;
    button.setAttribute("aria-busy", "true");
    let r = null;
    try {
      r = await fetch(GRUNN + "/oldwords", { method: "POST",
        body: new URLSearchParams({ act, word, rev: S.rev }),
        signal: AbortSignal.timeout(10000) });
      if (!r.ok || r.redirected) throw new Error(r.status);
      const state = await r.json();
      take(state);
      return state;
    } catch (e) {
      say(""); trouble(at, r);
      return null;
    } finally {
      sending = false;
      button.removeAttribute("aria-busy");
    }
  }

  // look asks how the drawer is now: another device may have used it.
  async function look() {
    const n = asked;
    let r;
    try {
      r = await fetch(GRUNN + "/oldwords/now",
        { signal: AbortSignal.timeout(8000) });
      if (r.status === 401) Fraakopla.utlogga(r);
      if (!r.ok || r.redirected) return;
      const state = await r.json();
      if (sending || n !== asked || state.rev === S.rev) return;
      const same = state.now.word === S.now.word &&
        !!state.now.back === !!S.now.back;
      take(state);
      mine = false; turned = same && turned;
      say(""); show(); drawer();
      if ($("look").open) face();
    } catch (e) { /* without a net the page is as it was */ }
  }

  // ---- The card ------------------------------------------------------

  function fill(p, w, hidden) {
    const word = $(p + "word"), norse = $(p + "norse");
    const g = w.gender || [], old = document.createElement("i");
    word.textContent = hidden ? "" : w.word;
    word.className = "word" + (g.length && !hidden ? " " + g[0] : "");
    $(p + "mean").textContent = !hidden ? w.meaning
      : w.meaning.split(", ").filter((m) =>
        !m.split(/[^a-zæøå]+/).includes(w.word)).join(", ");
    old.lang = "non"; old.textContent = w.norse;
    if (hidden && w.norse === w.word) {
      norse.replaceChildren("Skrive likt på norrønt.");
    } else if (w.compared) {
      norse.replaceChildren("Jamført med norrønt ", old,
        ". Opphavet er uvisst.");
    } else norse.replaceChildren("Norrønt ", old, ".");
    $(p + "from").textContent = CLASS[w.class] +
      (g.length ? ", " + g.map((x) => GENDER[x]).join(" eller ") : "") +
      ". " + (w.source ? "Nynorskordboka." : "Etter Aasen, 1873.");
  }

  function show() {
    const back = !!S.now.back, hidden = back && !turned;
    fill("", BY.get(S.now.word), hidden);
    $("a").textContent = !back ? "Hald på det"
      : hidden ? "Snu kortet" : "Snart att";
    $("b").textContent = back ? "Lat det kvila" : "Lat det gå";
    $("a").className = (back ? "" : "gold") + (hidden ? " one" : "");
    $("b").hidden = $("only").hidden = hidden;
    $("undo").hidden = !(mine && S.undo);
    changed = performance.now();
  }

  // A double tap must not answer for the next card.
  const tooSoon = () => performance.now() - changed < 300;

  async function answer(act, said, button) {
    if (tooSoon()) return;
    const key = S.now.word;
    const state = await send(act, key, $("said"), button);
    if (!state) return;
    mine = state.done; turned = false;
    say(state.done ? BY.get(key).word + said : "");
    show(); drawer();
  }

  $("a").onclick = () => {
    if (!S.now.back) answer("keep", " ligg i skuffa.", $("a"));
    else if (turned) answer("soon", " kjem snart att.", $("a"));
    else if (!tooSoon() && !sending) {
      turned = true; mine = false; say(""); show();
    }
  };
  $("b").onclick = () => S.now.back
    ? answer("rest", " kviler.", $("b"))
    : answer("pass", " gjekk forbi.", $("b"));
  $("undo").onclick = async () => {
    const state = await send("undo", "", $("said"), $("undo"));
    if (!state) return;
    mine = false; turned = state.done && !!S.now.back;
    say(""); show(); drawer();
    $("a").focus({ preventScroll: true });
  };

  // ---- The drawer ----------------------------------------------------

  const ABC = [...BY].sort(([, a], [, b]) =>
    a.word.localeCompare(b.word, "nn") || (a.id < b.id ? -1 : 1));

  function drawer() {
    const n = kept.size, theme = $("theme").value;
    $("count").textContent = WORDS.length + " ord. " +
      (n === 0 ? "Dei du held på, blir gylne."
        : n === 1 ? "Eitt er ditt." : n + " er dine.");
    $("edges").className = theme ? "edges theme" : "edges";
    $("edges").replaceChildren(...ABC
      .filter(([, w]) => !theme || w.theme === theme).map(([key, w]) => {
        if (!kept.has(key) && !theme) return document.createElement("i");
        const b = document.createElement("button");
        b.textContent = w.word; b.dataset.key = key;
        if (kept.has(key)) {
          b.className = "gold";
          b.setAttribute("aria-label", w.word + ", ditt");
        }
        return b;
      }));
  }
  $("theme").onchange = drawer;

  let looking = null;
  function face() {
    fill("l", BY.get(looking), false);
    $("lkeep").textContent = kept.has(looking) ? "Slepp det" : "Hald på det";
    $("lkeep").className = kept.has(looking) ? "" : "gold";
  }
  $("edges").onclick = (e) => {
    const b = e.target.closest("button");
    if (!b) return;
    looking = b.dataset.key; say(""); face(); $("look").showModal();
  };
  $("lkeep").onclick = async () => {
    const before = S.now.word;
    const state = await send(kept.has(looking) ? "drop" : "take", looking,
      $("lsaid"), $("lkeep"));
    if (!state) return;
    mine = false; turned = turned && S.now.word === before;
    say(""); face(); show(); drawer();
  };
  $("lclose").onclick = () => $("look").close();
  $("look").onclose = () => {
    const b = document.querySelector('#edges [data-key="' + looking + '"]');
    if (b) b.focus({ preventScroll: true });
  };
  $("look").onclick = (e) => {
    if (e.target !== $("look")) return;
    const r = $("look").getBoundingClientRect();
    if (e.clientY < r.top || e.clientY > r.bottom || e.clientX < r.left ||
      e.clientX > r.right) $("look").close();
  };

  function alone(key) {
    $("big").textContent = BY.get(key).word;
    $("alone").showModal();
  }
  $("only").onclick = () => alone(S.now.word);
  $("lonly").onclick = () => alone(looking);
  $("back").onclick = () => $("alone").close();

  // ---- The page ------------------------------------------------------

  show(); drawer(); changed = 0;
  // The page may come from the browser's own store (sw.js), or have been
  // open since yesterday.
  addEventListener("load", look);
  addEventListener("pageshow", (e) => { if (e.persisted) look(); });
  addEventListener("online", look);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") look();
  });
})();
