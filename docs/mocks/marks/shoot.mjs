// Draws the pictures: FIREFOX=<program> node shoot.mjs <folder>
// --screenshot makes Firefox headless. It has a profile of its own, thrown
// away after.
import { spawn } from "node:child_process";
import { existsSync } from "node:fs";
import { createServer } from "node:http";
import { readFile, mkdtemp, writeFile, rm, mkdir } from "node:fs/promises";
import { join, resolve, extname, sep } from "node:path";
import { tmpdir } from "node:os";
import { fileURLToPath } from "node:url";

const root = resolve(fileURLToPath(import.meta.url), "../../../..");
const out = resolve(process.argv[2] || "out");
const types = { ".html": "text/html", ".css": "text/css",
  ".js": "text/javascript", ".png": "image/png", ".jpg": "image/jpeg",
  ".woff2": "font/woff2" };
const server = createServer(async (q, r) => {
  try {
    const f = resolve(root, "." + new URL(q.url, "http://x").pathname);
    if (!f.startsWith(root + sep)) throw new Error("outside");
    const data = await readFile(f);
    r.setHeader("Content-Type", types[extname(f)] || "text/plain");
    r.end(data);
  } catch { r.statusCode = 404; r.end(); }
});
await new Promise((ok) => server.listen(0, "127.0.0.1", ok));
const at = `http://127.0.0.1:${server.address().port}/docs/mocks/marks/`;
await mkdir(out, { recursive: true });

const shots = { "a-list": "pair.html?view=list",
  "b-notebook": "pair.html?view=notebook",
  "c-cards": "pair.html?view=cards",
  "d-pick": "pair.html?view=pick", "e-ways": "ways.html" };
const prefs = { "permissions.default.desktop-notification": 2,
  "permissions.default.geo": 2, "permissions.default.camera": 2,
  "permissions.default.microphone": 2, "alerts.useSystemBackend": false,
  "app.update.enabled": false,
  "datareporting.policy.dataSubmissionEnabled": false };
let bad = 0;
for (const [name, page] of Object.entries(shots)) {
  const dir = await mkdtemp(join(tmpdir(), "marks-"));
  await writeFile(join(dir, "user.js"), Object.entries(prefs).map(([k, v]) =>
    `user_pref("${k}", ${JSON.stringify(v)});`).join("\n"));
  const file = join(out, name + ".png");
  await rm(file, { force: true });
  const p = spawn(process.env.FIREFOX || "firefox", [
    "-no-remote", "-profile", dir, "--window-size=2700,960",
    "--screenshot", file, at + page + "#2"],
    { stdio: process.env.LOUD ? "inherit" : "ignore" });
  const late = setTimeout(() => p.kill(), 60000);
  const code = await new Promise((ok) => p.on("exit", ok));
  clearTimeout(late);
  await rm(dir, { recursive: true, force: true });
  const ok = existsSync(file);
  if (!ok) bad++;
  console.log(name, ok ? "ok" : "no picture, exit " + code);
}
server.close();
process.exitCode = bad ? 1 : 0;
