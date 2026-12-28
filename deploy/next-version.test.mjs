// node --test deploy/next-version.test.mjs
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const script = fileURLToPath(new URL("next-version.sh", import.meta.url));

/** A repository with master and dev, and a stand-in for gh that prints the labels of a merge. */
function repository(t) {
  const root = mkdtempSync(join(tmpdir(), "next-version-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const cwd = join(root, "repo");
  mkdirSync(cwd);
  const gh = join(root, "gh");
  writeFileSync(gh, `#!/bin/sh\nsha=\${2%/pulls}\ncat "${root}/\${sha##*/}" 2> /dev/null || true\n`);
  chmodSync(gh, 0o755);
  const env = {
    ...process.env, PATH: `${root}:${process.env.PATH}`, GITHUB_REPOSITORY: "owner/game",
    GIT_CONFIG_GLOBAL: "/dev/null", GIT_CONFIG_NOSYSTEM: "1",
    GIT_AUTHOR_NAME: "t", GIT_AUTHOR_EMAIL: "t@example.com", GIT_COMMITTER_NAME: "t", GIT_COMMITTER_EMAIL: "t@example.com",
  };
  const git = (...args) => execFileSync("git", args, { cwd, env, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] }).trim();
  git("init", "-q", "-b", "master");
  git("commit", "-q", "--allow-empty", "-m", "first");
  git("branch", "dev");
  return {
    git,
    /** Merges a change of dev to master, with these labels on its pull request. */
    merge(labels = [], devTag) {
      git("checkout", "-q", "dev");
      git("commit", "-q", "--allow-empty", "-m", "change");
      if (devTag) git("tag", devTag);
      git("checkout", "-q", "master");
      git("merge", "-q", "--no-ff", "-m", "merge", "dev");
      writeFileSync(join(root, git("rev-parse", "HEAD")), labels.map((l) => `${l}\n`).join(""));
    },
    version() {
      const { status, stdout, stderr } = spawnSync(script, { cwd, env, encoding: "utf8" });
      return status === 0 ? stdout.trim() : `error: ${stderr.trim()}`;
    },
  };
}

test("the label of the pull request says what grows", (t) => {
  const cases = [
    [[], "1.9.11"],
    [["bug"], "1.9.11"],
    [["improvement"], "1.9.11"],
    [["minor"], "1.10.0"],
    [["bug", "minor"], "1.10.0"],
    [["minor", "major"], "2.0.0"],
  ];
  for (const [labels, expected] of cases) {
    const repo = repository(t);
    repo.git("tag", "1.9.9");
    repo.git("tag", "1.9.10");
    repo.git("tag", "3.0"); // not a version
    repo.merge(labels);
    assert.equal(repo.version(), expected);
  }
});

test("the labels of a failed deployment are not lost", (t) => {
  const repo = repository(t);
  repo.git("tag", "0.1.2");
  repo.merge(["minor"]);
  repo.merge();
  assert.equal(repo.version(), "0.2.0");
  repo.git("tag", "0.2.0");
  repo.merge();
  assert.equal(repo.version(), "0.2.1");
});

test("a tagged commit keeps its version", (t) => {
  const repo = repository(t);
  repo.git("tag", "0.1.2");
  repo.merge(["minor"]);
  repo.git("tag", "0.2.0");
  assert.equal(repo.version(), "0.2.0");
  repo.merge([], "0.5.0");
  assert.equal(repo.version(), "0.5.0");
});

test("a version is not given twice", (t) => {
  const repo = repository(t);
  repo.git("tag", "0.1.2");
  repo.merge();
  const old = repo.git("rev-parse", "HEAD");
  repo.merge();
  repo.git("tag", "0.1.3");
  repo.git("checkout", "-q", old);
  assert.match(repo.version(), /^error: 0\.1\.3 is already/);
});

test("without a version to count from there is an error", (t) => {
  const repo = repository(t);
  repo.merge();
  assert.match(repo.version(), /^error: There is no tag/);
});
