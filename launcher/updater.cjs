// The Node.js launcher's update: brings the Git clone GP Studio runs from up
// to date. Used by gpstudio.cjs for the UI's Update button.
//
// Git runs only when the person presses the button. check() fetches and
// reports what is new; apply() moves to exactly the commit check() reported,
// fast-forward only, and rebuilds. Nothing from the browser reaches a command.
"use strict";

const { spawn } = require("child_process");

const FETCH_TIMEOUT = 2 * 60 * 1000;
const MAX_CHANGES = 15;

/** Runs a program without a shell; resolves with its trimmed output, rejects with what it printed. */
function run(cmd, args, { cwd, env, timeout, showErrors } = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(cmd, args, {
      cwd, timeout, windowsHide: true, env: { ...process.env, ...env },
      stdio: ["ignore", "pipe", showErrors ? "inherit" : "pipe"],
    });
    let out = "";
    let err = "";
    child.stdout.setEncoding("utf8").on("data", (d) => { out += d; });
    child.stderr?.setEncoding("utf8").on("data", (d) => { err += d; });
    child.on("error", reject);
    child.on("close", (code, signal) => {
      if (code === 0) return resolve(out.trim());
      const e = new Error(signal ? `${cmd} ${args[0]} took too long and was stopped` : err.trim() || `${cmd} ${args[0]} failed (exit code ${code})`);
      e.exitCode = code;
      reject(e);
    });
  });
}

// Never stop to ask for a password in a window nobody is looking at.
const gitIn = (root) => (...args) => run("git", args, { cwd: root, env: { GIT_TERMINAL_PROMPT: "0" }, timeout: args[0] === "fetch" ? FETCH_TIMEOUT : undefined });

/**
 * The version of a commit: major.minor from internal/brand/brand.go and the
 * number of commits as the last part, so every update has a higher number.
 * Null when it cannot be told (no Git, not a clone, or a shallow clone).
 */
async function versionAt(root, ref = "HEAD") {
  const git = gitIn(root);
  try {
    if ((await git("rev-parse", "--show-prefix")) !== "") return null; // a folder inside some other repository
    if ((await git("rev-parse", "--is-shallow-repository")) !== "false") return null;
    const m = (await git("show", `${ref}:internal/brand/brand.go`)).match(/var Version = "(\d+)\.(\d+)\./);
    if (!m) return null;
    return { version: `${m[1]}.${m[2]}.${await git("rev-list", "--count", ref)}`, commit: await git("rev-parse", "--short", ref) };
  } catch {
    return null;
  }
}

/**
 * build: rebuilds GP Studio from the files in root; rejects when that fails.
 * running: the commit the running GP Studio was built from. The clone can be
 * ahead of it (someone ran git pull); that is an update too, even though
 * there is nothing left to download. Unknown: taken to be the clone's HEAD.
 */
function createUpdater({ root, build, running }) {
  const git = gitIn(root);
  let checked = null; // the commit check() last reported as new
  let busy = false;

  const exclusive = async (fn) => {
    if (busy) throw new Error("An update is already running.");
    busy = true;
    try { return await fn(); } finally { busy = false; }
  };

  const check = () => exclusive(async () => {
    checked = null;
    let prefix;
    try {
      prefix = await git("rev-parse", "--show-prefix");
    } catch (e) {
      throw new Error(e.code === "ENOENT" ? "Git was not found. Install it from https://git-scm.com/downloads." : `This copy of GP Studio is not a Git clone, so it cannot update itself (${root}).`);
    }
    if (prefix !== "") throw new Error(`This copy of GP Studio is not a Git clone, so it cannot update itself (${root}).`);
    let upstream;
    try {
      upstream = await git("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}");
    } catch {
      throw new Error("The current Git branch does not follow a remote branch. Run `git switch main` in the GP Studio folder, then check again.");
    }
    try {
      await git("fetch", "--quiet");
    } catch (e) {
      throw new Error(`Could not reach the repository. ${e.message}`);
    }
    const tip = await git("rev-parse", "@{upstream}");
    const [ahead, behind] = (await git("rev-list", "--left-right", "--count", `HEAD...${tip}`)).split(/\s+/).map(Number);
    const head = await git("rev-parse", "HEAD");
    const target = behind > 0 ? tip : head;
    const from = running && await git("cat-file", "-e", `${running}^{commit}`).then(() => true, () => false) ? running : head;
    const available = behind > 0 || Number(await git("rev-list", "--count", `${from}..${target}`)) > 0;
    const can_apply = available && (behind === 0 || ahead === 0);
    const status = { available, can_apply, latest: (await versionAt(root, target))?.version ?? "", changes: [], more: 0 };
    if (!available) return status;
    const log = await git("log", "--no-merges", `--max-count=${MAX_CHANGES}`, "--format=%h%x09%cs%x09%s", `${from}..${target}`);
    status.changes = log.split("\n").filter(Boolean).map((l) => {
      const [id, date, ...text] = l.split("\t");
      return { id, date, text: text.join("\t") };
    });
    status.more = Math.max(0, Number(await git("rev-list", "--no-merges", "--count", `${from}..${target}`)) - status.changes.length);
    if (!can_apply) status.reason = `This copy has ${ahead} commit(s) of its own that are not in ${upstream}. Merge or push them with Git first.`;
    else checked = target;
    return status;
  });

  const apply = () => exclusive(async () => {
    if (!checked) throw new Error("Check for updates first.");
    const before = await git("rev-parse", "HEAD");
    try {
      await git("merge", "--ff-only", "--quiet", checked);
    } catch (e) {
      throw new Error(`Nothing was changed: Git could not apply the update. ${e.message}`);
    }
    try {
      await build();
    } catch (e) {
      // --keep goes back without touching files the person changed.
      const back = await git("reset", "--keep", before).then(() => "Went back to the version you had.", (r) => `Going back failed too: ${r.message}`);
      throw new Error(`The new version could not be built. ${back} ${e.message}`);
    }
    checked = null;
  });

  return { check, apply };
}

module.exports = { createUpdater, versionAt, run };
