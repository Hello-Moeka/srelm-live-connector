import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const rootDir = path.resolve(__dirname, "..");
const entryFile = path.join(rootDir, "tests", "monopoly.test.ts");
const outFile = path.join(rootDir, ".tmp-monopoly-tests.mjs");

await build({
  entryPoints: [entryFile],
  outfile: outFile,
  bundle: true,
  platform: "node",
  format: "esm",
  target: "node20",
  external: ["node:*"],
  sourcemap: "inline",
});

try {
  execFileSync(process.execPath, ["--test", outFile], {
    cwd: rootDir,
    stdio: "inherit",
  });
} finally {
  fs.rmSync(outFile, { force: true });
}
