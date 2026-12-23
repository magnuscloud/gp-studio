// node --test launcher/   (needs Git; uses throwaway local repositories only)
"use strict";
const test = require("node:test");
const assert = require("node:assert");
const fs = require("fs");
const os = require("os");
const path = require("path");
const { execFileSync } = require("child_process");
const { createUpdater, versionAt } = require("./updater.cjs");

const git = (cwd, ...args) => execFileSync("git", ["-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", ...args], { cwd, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] }).trim();

function commit(dir, file, text, message) {
  fs.mkdirSync(path.dirname(path.join(dir, file)), { recursive: true });
  fs.writeFileSync(path.join(dir, file), text);
  git(dir, "add", "-A");
  git(dir, "commit", "-q", "-m", message);
}

/** A "published" repository with two commits, and a clone of it. */
function setup(t) {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "gpstudio-updater-"));
  t.after(() => fs.rmSync(base, { recursive: true, force: true, maxRetries: 5 }));
  const origin = path.join(base, "origin");
  const clone = path.join(base, "clone");
  fs.mkdirSync(origin);
  git(origin, "init", "-q", "-b", "main");
  commit(origin, "internal/brand/brand.go", 'var Version = "0.1.0-dev"\n', "First");
  commit(origin, "a.txt", "one\n", "Second");
  git(base, "clone", "-q", origin, clone);
  return { base, origin, clone, head: () => git(clone, "rev-parse", "HEAD") };
}

test("up to date", async (t) => {
  const { clone } = setup(t);
  const u = createUpdater({ root: clone, build: async () => assert.fail("must not build") });
  const s = await u.check();
  assert.equal(s.available, false);
  assert.equal(s.latest, "0.1.2");
  await assert.rejects(u.apply(), /Check for updates first/);
});

test("applies exactly the commit that was checked, and rebuilds", async (t) => {
  const { origin, clone, head } = setup(t);
  commit(origin, "a.txt", "two\n", "Third\twith a tab");
  const want = git(origin, "rev-parse", "HEAD");
  let builds = 0;
  const u = createUpdater({ root: clone, build: async () => { builds++; } });
  const s = await u.check();
  assert.deepEqual([s.available, s.can_apply, s.latest, s.more], [true, true, "0.1.3", 0]);
  assert.equal(s.changes[0].text, "Third\twith a tab");
  commit(origin, "a.txt", "three\n", "Pushed after the check");
  git(clone, "fetch", "-q");
  await u.apply();
  assert.equal(head(), want);
  assert.equal(builds, 1);
  assert.equal((await versionAt(clone)).version, "0.1.3");
});

test("the clone was pulled while an older build kept running", async (t) => {
  const { origin, clone, head } = setup(t);
  const running = head();
  commit(origin, "a.txt", "two\n", "Third");
  git(clone, "pull", "-q", "--ff-only");
  let builds = 0;
  const u = createUpdater({ root: clone, running, build: async () => { builds++; } });
  const s = await u.check();
  assert.deepEqual([s.available, s.can_apply, s.latest], [true, true, "0.1.3"]);
  assert.deepEqual(s.changes.map((c) => c.text), ["Third"]);
  await u.apply();
  assert.equal(builds, 1);
  // Restarted on the new build: nothing more to do.
  assert.equal((await createUpdater({ root: clone, running: head(), build: async () => {} }).check()).available, false);
  // A pull that is itself behind again: everything since the running build is listed.
  commit(origin, "a.txt", "three\n", "Fourth");
  const s2 = await createUpdater({ root: clone, running, build: async () => {} }).check();
  assert.deepEqual([s2.latest, s2.changes.map((c) => c.text)], ["0.1.4", ["Fourth", "Third"]]);
  // A commit this clone does not have is ignored.
  assert.equal((await createUpdater({ root: clone, running: "0".repeat(40), build: async () => {} }).check()).available, true);
});

test("a failed build goes back and keeps local edits", async (t) => {
  const { origin, clone, head } = setup(t);
  commit(origin, "b.txt", "new\n", "Third");
  fs.writeFileSync(path.join(clone, "a.txt"), "mine\n");
  const before = head();
  const u = createUpdater({ root: clone, build: async () => { throw new Error("compile error"); } });
  await u.check();
  await assert.rejects(u.apply(), /Went back to the version you had\. compile error/);
  assert.equal(head(), before);
  assert.equal(fs.readFileSync(path.join(clone, "a.txt"), "utf8"), "mine\n");
});

test("local edits in the way: nothing changes", async (t) => {
  const { origin, clone, head } = setup(t);
  commit(origin, "a.txt", "two\n", "Third");
  fs.writeFileSync(path.join(clone, "a.txt"), "mine\n");
  const before = head();
  const u = createUpdater({ root: clone, build: async () => assert.fail("must not build") });
  await u.check();
  await assert.rejects(u.apply(), /Nothing was changed/);
  assert.equal(head(), before);
  assert.equal(fs.readFileSync(path.join(clone, "a.txt"), "utf8"), "mine\n");
});

test("own commits: reported, not applied", async (t) => {
  const { origin, clone } = setup(t);
  commit(origin, "a.txt", "two\n", "Third");
  commit(clone, "c.txt", "mine\n", "Mine");
  const u = createUpdater({ root: clone, build: async () => assert.fail("must not build") });
  const s = await u.check();
  assert.deepEqual([s.available, s.can_apply], [true, false]);
  assert.match(s.reason, /1 commit\(s\) of its own/);
  await assert.rejects(u.apply(), /Check for updates first/);
});

test("not a clone, and a folder inside another repository", async (t) => {
  const { base, clone } = setup(t);
  const plain = path.join(base, "plain");
  const nested = path.join(clone, "nested");
  for (const root of [plain, nested]) {
    fs.mkdirSync(root);
    await assert.rejects(createUpdater({ root, build: async () => {} }).check(), /not a Git clone/);
    assert.equal(await versionAt(root), null);
  }
});
