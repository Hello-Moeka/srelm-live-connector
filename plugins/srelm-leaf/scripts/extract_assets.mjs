import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';

const EXPECTED_DS_SHA256 = '6e913ff0dfc9a96db5322db7f4f37484d01c7c395050b6bb2e41c0bab0f0b072';

const ROOT_DIR = path.resolve(import.meta.dirname, '..');
const WEB_ASSETS_DIR = path.join(ROOT_DIR, 'web', 'src', 'assets');

const LEAF_NAMES = [
  'Birch_A',
  'Birch_B',
  'Hazel_A',
  'Hazel_B',
  'Lombardy',
  'London_Plane_A',
  'London_Plane_B',
  'Maple',
  'Sessile_Oak_A',
  'Sessile_Oak_B',
  'Sweet_Chestnut_A',
  'Sweet_Chestnut_B',
  'Sycamore',
  'Tulip_Poplar',
  'Willow_A',
  'Willow_B',
  'Wych_Elm',
];

const UI_EXTERNAL_SOUNDS = [
  'Currency',
  'Dialogue_Expression',
  'Electric',
  'Explosion',
  'Lock',
  'Menu_Open',
  'Purchase',
  'Sell',
  'Unlock',
  'Warning',
];

const INLINE_AUDIO_VARS = [
  { varName: 'Fs', outName: 'Dialogue_Blip.mp3' },
  { varName: 'zs', outName: 'Highlight.mp3' },
  { varName: 'Vs', outName: 'Menu_Close.mp3' },
];

const INLINE_IMAGE_VARS = [
  { varName: 'qM', outName: 'mouse_right.png' },
  { varName: 'JM', outName: 'arrow_up_filled.png' },
  { varName: 'YM', outName: 'arrow_up_outline.png' },
  { varName: 'XM', outName: 'arrow_down_filled.png' },
  { varName: 'ZM', outName: 'arrow_down_outline.png' },
  { varName: 'QM', outName: 'arrow_left_filled.png' },
  { varName: '$M', outName: 'arrow_left_outline.png' },
  { varName: 'eN', outName: 'arrow_right_filled.png' },
  { varName: 'tN', outName: 'arrow_right_outline.png' },
  { varName: 'nN', outName: 'key_tab.png' },
  { varName: 'rN', outName: 'mouse_middle.png' },
];

function sha256File(filePath) {
  const buf = fs.readFileSync(filePath);
  return crypto.createHash('sha256').update(buf).digest('hex');
}

function findHashedFile(dir, baseName, ext) {
  const prefix = `${baseName}-`;
  const entries = fs.readdirSync(dir);
  const match = entries.find((name) => name.startsWith(prefix) && name.endsWith(ext));
  if (!match) {
    throw new Error(`Missing hashed asset ${baseName}*${ext} in ${dir}`);
  }
  return path.join(dir, match);
}

function extractDataUri(bundleText, varName, expectedMime) {
  const escapedVar = varName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const regex = new RegExp(`\\b${escapedVar}=` + '`data:' + expectedMime + ';base64,([^`]+)`');
  const match = bundleText.match(regex);
  if (!match) {
    // Fallback for variable names starting with '$' where \b before '$' does not match
    const altRegex = new RegExp(`(?:^|[,;\\s])${escapedVar}=` + '`data:' + expectedMime + ';base64,([^`]+)`');
    const altMatch = bundleText.match(altRegex);
    if (!altMatch) {
      throw new Error(`Could not locate inline data URI for variable ${varName} (${expectedMime})`);
    }
    return Buffer.from(altMatch[1], 'base64');
  }
  return Buffer.from(match[1], 'base64');
}

function main() {
  const args = process.argv.slice(2);
  let dsPath = process.env.LEAF_DS_PATH || '';
  let extractedDir = process.env.LEAF_EXTRACTED_DIR || '';
  for (let i = 0; i < args.length; i += 1) {
    if (args[i] === '--ds' && args[i + 1]) {
      dsPath = args[++i];
    } else if (args[i] === '--extracted' && args[i + 1]) {
      extractedDir = args[++i];
    }
  }
  if (!extractedDir) {
    throw new Error('Missing extracted directory: pass --extracted <dir> or set LEAF_EXTRACTED_DIR');
  }

  if (dsPath && fs.existsSync(dsPath)) {
    const actualSha = sha256File(dsPath);
    if (actualSha !== EXPECTED_DS_SHA256) {
      throw new Error(`SHA-256 mismatch for ${dsPath}: got ${actualSha}, expected ${EXPECTED_DS_SHA256}`);
    }
    console.log(`Verified .ds SHA-256: ${actualSha}`);
  } else {
    console.warn(`Warning: .ds source not provided or absent; extracting directly from ${extractedDir}`);
  }

  const assetsSrcDir = path.join(extractedDir, 'assets');
  if (!fs.existsSync(assetsSrcDir)) {
    throw new Error(`Extracted assets directory not found: ${assetsSrcDir}`);
  }

  const leavesOutDir = path.join(WEB_ASSETS_DIR, 'leaves');
  const uiOutDir = path.join(WEB_ASSETS_DIR, 'ui');
  const leafSoundsOutDir = path.join(WEB_ASSETS_DIR, 'sounds', 'leaves');
  const uiSoundsOutDir = path.join(WEB_ASSETS_DIR, 'sounds', 'ui');

  for (const dir of [leavesOutDir, uiOutDir, leafSoundsOutDir, uiSoundsOutDir]) {
    fs.mkdirSync(dir, { recursive: true });
  }

  let copiedCount = 0;

  for (const leaf of LEAF_NAMES) {
    const src = findHashedFile(assetsSrcDir, leaf, '.png');
    const dst = path.join(leavesOutDir, `${leaf}.png`);
    fs.copyFileSync(src, dst);
    copiedCount++;
  }

  // leaf_bag.png
  {
    const src = findHashedFile(assetsSrcDir, 'leaf_bag', '.png');
    const dst = path.join(uiOutDir, 'leaf_bag.png');
    fs.copyFileSync(src, dst);
    copiedCount++;
  }

  // Flower_1..10.mp3
  for (let i = 1; i <= 10; i++) {
    const name = `Flower_${i}`;
    const src = findHashedFile(assetsSrcDir, name, '.mp3');
    const dst = path.join(leafSoundsOutDir, `${name}.mp3`);
    fs.copyFileSync(src, dst);
    copiedCount++;
  }

  // External UI sounds
  for (const snd of UI_EXTERNAL_SOUNDS) {
    const src = findHashedFile(assetsSrcDir, snd, '.mp3');
    const dst = path.join(uiSoundsOutDir, `${snd}.mp3`);
    fs.copyFileSync(src, dst);
    copiedCount++;
  }

  // Inline audio & images from JS bundle
  const bundlePath = findHashedFile(assetsSrcDir, 'index', '.js');
  const bundleText = fs.readFileSync(bundlePath, 'utf8');

  for (const item of INLINE_AUDIO_VARS) {
    const buf = extractDataUri(bundleText, item.varName, 'audio/mpeg');
    fs.writeFileSync(path.join(uiSoundsOutDir, item.outName), buf);
    copiedCount++;
  }

  for (const item of INLINE_IMAGE_VARS) {
    const buf = extractDataUri(bundleText, item.varName, 'image/png');
    fs.writeFileSync(path.join(uiOutDir, item.outName), buf);
    copiedCount++;
  }

  console.log(`Extracted ${copiedCount} assets into ${WEB_ASSETS_DIR}`);
}

main();
