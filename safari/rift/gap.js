// The page in the gap. It asks for its word by the number in its address,
// and says how high it is, so the gap can follow.
(function () {
  "use strict";

  var id = location.hash.slice(1), into = document.getElementById("card");
  var said = 0;

  function tell(what, more) {
    return browser.runtime.sendMessage(
      Object.assign({ what: what, id: id }, more));
  }
  function height() {
    var h = into.offsetHeight;
    if (h && h !== said) tell("height", { height: said = h });
  }

  new ResizeObserver(height).observe(into);
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape") tell("shut");
  });
  tell("card").then(function (q) {
    if (q) RiftCard.fill(document, into, q, height, function () {
      return true;
    });
  });
})();
