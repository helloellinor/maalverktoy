// The key from «Telefonar» on the library's page /readers. It is kept in
// the extension and shown to nobody.
"use strict";

const field = document.getElementById("token");
const said = document.getElementById("said");

browser.storage.local.get("token").then(({ token }) => {
  if (token) said.textContent = "Ein nykel er lagra.";
});
document.getElementById("form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const token = field.value.trim();
  if (token) await browser.storage.local.set({ token });
  else await browser.storage.local.remove("token");
  field.value = "";
  said.textContent = token ? "Lagra." : "Nykelen er borte.";
});
