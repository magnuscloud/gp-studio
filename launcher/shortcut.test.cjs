// node --test launcher/shortcut.test.cjs   (Windows only; skipped elsewhere)
"use strict";
const test = require("node:test");
const assert = require("node:assert");
const fs = require("fs");
const os = require("os");
const path = require("path");
const { spawnSync } = require("child_process");

test("create-shortcut.cmd makes a shortcut that starts the UI and closes its window", { skip: process.platform !== "win32" }, (t) => {
  const tmp = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), "gpstudio-lnk-")));
  t.after(() => fs.rmSync(tmp, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }));
  const clone = path.join(tmp, "1. My Git & more", "gp-studio");
  const desktop = path.join(tmp, "My Desktop");
  fs.mkdirSync(clone, { recursive: true });
  fs.mkdirSync(desktop);
  const script = path.join(clone, "create-shortcut.cmd");
  fs.copyFileSync(path.join(__dirname, "..", "create-shortcut.cmd"), script);
  // Stands in for the launcher: records how it was started, then returns.
  fs.writeFileSync(path.join(clone, "gpstudio.cjs"),
    'require("fs").writeFileSync("started.json", JSON.stringify({ cwd: process.cwd(), args: process.argv.slice(2) }));');

  const cmd = (line) => spawnSync("cmd.exe", ["/d", "/s", "/c", `"${line}"`],
    { windowsVerbatimArguments: true, encoding: "utf8", input: "\r\n", timeout: 60000 });
  // Twice: running it again replaces the shortcut.
  for (let i = 0; i < 2; i++) {
    const r = cmd(`"${script}" "${desktop}"`);
    assert.equal(r.status, 0, r.stdout + r.stderr);
  }
  assert.deepEqual(fs.readdirSync(desktop), ["GP Studio.lnk"]);

  // Open the shortcut as a double-click does; /wait returns when its window closes.
  const r = cmd(`start "" /wait "${path.join(desktop, "GP Studio.lnk")}"`);
  assert.equal(r.error, undefined, "the shortcut's window stayed open");
  const started = JSON.parse(fs.readFileSync(path.join(clone, "started.json"), "utf8"));
  assert.deepEqual(started, { cwd: clone, args: ["ui"] });
});
