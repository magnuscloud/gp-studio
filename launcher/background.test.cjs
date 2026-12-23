// node --test launcher/background.test.cjs   (needs Go: it builds and starts the real UI)
"use strict";
const test = require("node:test");
const assert = require("node:assert");
const fs = require("fs");
const os = require("os");
const path = require("path");
const { spawnSync } = require("child_process");

const LAUNCHER = path.join(__dirname, "..", "gpstudio.cjs");

test("ui starts in the background, a rerun takes its place, and Quit stops it", async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "gpstudio-bg-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }));
  const port = 20000 + (process.pid % 20000);
  // Its own home, so it does not meet a real UI's session; Go keeps its caches.
  const [GOMODCACHE, GOCACHE] = spawnSync("go", ["env", "GOMODCACHE", "GOCACHE"], { encoding: "utf8" }).stdout.trim().split(/\r?\n/);
  const env = { ...process.env, GOMODCACHE, GOCACHE, HOME: dir, XDG_CACHE_HOME: dir, APPDATA: dir };
  // Returning at all shows that the command does not wait for the UI to end.
  const start = () => {
    const r = spawnSync(process.execPath, [LAUNCHER, "ui", "--no-open", "--port", String(port), "--dir", dir], { env, encoding: "utf8", timeout: 5 * 60 * 1000 });
    assert.equal(r.status, 0, r.stdout + r.stderr);
    const m = r.stdout.match(/http:\/\/127\.0\.0\.1:(\d+)\/#token=([0-9a-f]{64})/);
    assert.ok(m, r.stdout + r.stderr);
    return { url: `http://127.0.0.1:${m[1]}`, port: Number(m[1]), headers: { "X-GPStudio-Token": m[2], "Content-Type": "application/json" } };
  };
  const live = (ui) => fetch(ui.url + "/api/live", { headers: ui.headers }).then((r) => r.status);
  const quit = (ui) => fetch(ui.url + "/api/quit", { method: "POST", headers: ui.headers, body: "{}" });

  const first = start();
  t.after(() => quit(first).catch(() => {}));
  assert.equal(await live(first), 200);

  const second = start();
  t.after(() => quit(second).catch(() => {}));
  assert.equal(second.port, port, "the rerun should take over the port");
  assert.equal(await live(second), 200);
  assert.equal(await live(first), 401);

  assert.equal((await quit(second)).status, 200);
  for (let i = 0; ; i++) {
    const up = await live(second).then(() => true, () => false);
    if (!up) break;
    assert.ok(i < 50, "still running after Quit");
    await new Promise((r) => setTimeout(r, 100));
  }
});
