// Fails when a plugin's code changed but its version didn't go up, because Arcane only offers newer versions as updates.
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";

function git(...args: string[]) {
  return execFileSync("git", args, { encoding: "utf8" }).trim();
}

function version(source: string) {
  return /^\s*Version:\s*"([^"]+)"/m.exec(source)?.[1];
}

const fork = git("merge-base", process.argv[2] ?? "origin/main", "HEAD");
const code = ["plugins/*/*.go", "plugins/*/src/*", ":!plugins/*/*_test.go"];
const ids = new Set(git("diff", "--name-only", fork, "--", ...code).split("\n").filter(Boolean).map((file) => file.split("/")[1]));

for (const id of ids) {
  const path = `plugins/${id}/main.go`;
  if (!existsSync(path) || !git("ls-tree", "--name-only", fork, path)) continue; // Removed or new.
  const before = version(git("show", `${fork}:${path}`));
  const after = version(readFileSync(path, "utf8"));
  // shortcut: compares numbers only, use a semver package if plugins start shipping prereleases like 1.0.0-rc.1
  const raised = after && (!before || after.localeCompare(before, undefined, { numeric: true }) > 0);
  console.log(`${raised ? "ok  " : "FAIL"} ${id}: ${before} -> ${after}`);
  if (raised) continue;
  console.log(`::error file=${path}::${id} changed, so raise Version above ${before}. Arcane only offers newer versions as updates.`);
  process.exitCode = 1;
}
