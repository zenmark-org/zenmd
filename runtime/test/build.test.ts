import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "vitest";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const frontend = resolve(root, "..", "apps", "zenmark", "frontend");

// One build of the runtime: zen.js is a classic IIFE (no module syntax,
// loadable by <script src>), next to zen.css. runtime/dist is committed, so
// that Go programs can import the engine without npm: a fresh build, made in
// a folder of its own, must give the same files.
test("the runtime builds to a classic IIFE and a stylesheet, the ones committed in runtime/dist", () => {
  const out = mkdtempSync(join(tmpdir(), "zen-runtime-"));
  try {
    execFileSync("npm", ["--prefix", "../../../runtime", "run", "build", "--", "--outDir", out], { cwd: frontend, stdio: "pipe" });
    const js = readFileSync(join(out, "zen.js"), "utf8");
    expect(js.length).toBeGreaterThan(1000);
    expect(js).not.toMatch(/^\s*import[\s{*"']/m);
    expect(js).not.toMatch(/^\s*export[\s{*]/m);
    expect(js).toMatch(/^\s*(var |\(function|!function|\(\(\)=>)/);
    expect(readFileSync(join(out, "zen.css"), "utf8")).toContain("--");

    const dist = join(root, "dist");
    const stale = "runtime/dist is out of date: run `npm run build` in runtime/ and commit it";
    expect(existsSync(dist) ? readdirSync(dist).sort() : [], stale).toEqual(readdirSync(out).sort());
    for (const f of readdirSync(out)) expect(readFileSync(join(dist, f)).equals(readFileSync(join(out, f))), `${f}: ${stale}`).toBe(true);
  } finally {
    rmSync(out, { recursive: true, force: true });
  }
}, 60_000);

// `task dev` must not leave an unminified runtime in the committed runtime/dist.
test("the development build makes the same runtime as the production build", () => {
  const scripts = JSON.parse(readFileSync(join(frontend, "package.json"), "utf8")).scripts;
  expect(scripts["build:dev"]).toContain("npm run build:runtime");
  expect(JSON.parse(readFileSync(join(root, "package.json"), "utf8")).scripts).not.toHaveProperty("build:dev");
});

test("the app build no longer produces frontend/dist/static", () => {
  expect(existsSync(join(frontend, "dist", "static"))).toBe(false);
  const scripts = JSON.parse(readFileSync(join(frontend, "package.json"), "utf8")).scripts;
  expect(scripts.build).not.toContain("static");
  expect(scripts["build:dev"]).not.toContain("static");
});
