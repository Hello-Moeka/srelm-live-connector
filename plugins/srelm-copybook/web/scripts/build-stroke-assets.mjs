import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import JSZip from "jszip";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const webDir = path.resolve(__dirname, "..");
const dataDir = path.join(webDir, "node_modules", "hanzi-writer-data");
const outDir = path.resolve(webDir, "..", "plugin", "strokedata");

if (!fs.existsSync(dataDir)) {
  console.error(`Missing hanzi-writer-data at ${dataDir}`);
  process.exit(1);
}

fs.mkdirSync(outDir, { recursive: true });

const countsOut = path.join(outDir, "stroke-counts.json");
const zipOut = path.join(outDir, "strokes.zip");

const files = fs.readdirSync(dataDir).filter((f) => {
  if (!f.endsWith(".json")) return false;
  if (f === "all.json" || f === "package.json") return false;
  const stem = f.slice(0, -5);
  return [...stem].length === 1;
});

files.sort();

const counts = {};
const zip = new JSZip();

for (const file of files) {
  const ch = file.slice(0, -5);
  const raw = fs.readFileSync(path.join(dataDir, file), "utf-8");
  const parsed = JSON.parse(raw);
  if (!Array.isArray(parsed.strokes) || !Array.isArray(parsed.medians)) {
    continue;
  }
  const strokeCount = parsed.strokes.length;
  if (strokeCount <= 0) continue;

  counts[ch] = strokeCount;

  const cp = ch.codePointAt(0);
  if (cp === undefined) continue;
  const hexName = `${cp.toString(16).toLowerCase()}.json`;
  const compact = JSON.stringify({
    strokes: parsed.strokes,
    medians: parsed.medians,
  });
  zip.file(hexName, compact);
}

fs.writeFileSync(countsOut, JSON.stringify(counts), "utf-8");

const zipBuf = await zip.generateAsync({
  type: "nodebuffer",
  compression: "DEFLATE",
  compressionOptions: { level: 9 },
});
fs.writeFileSync(zipOut, zipBuf);

console.log(
  `Generated stroke assets: ${Object.keys(counts).length} chars, ` +
    `counts=${(fs.statSync(countsOut).size / 1024).toFixed(1)} KiB, ` +
    `zip=${(zipBuf.length / 1024 / 1024).toFixed(2)} MiB`,
);
