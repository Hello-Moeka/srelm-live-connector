import Decimal from 'break_eternity.js';

export type DecimalSource = Decimal | number | string;

const SUFFIXES = ['', 'K', 'M', 'B', 'T', 'Qa', 'Qi', 'Sx', 'Sp', 'Oc', 'No', 'Dc'];
const MAX_SUFFIX_IDX = SUFFIXES.length - 1;
const EXP_THRESHOLD = 1e36;

export function toDecimal(value: DecimalSource): Decimal {
  return value instanceof Decimal ? value : new Decimal(value);
}

export function formatDecimal(value: DecimalSource, decimals = 1): string {
  const n = toDecimal(value);
  if (n.lt(1e3)) {
    return n.toNumber().toFixed(2).replace(/\.?0+$/, '');
  }
  if (n.gte(EXP_THRESHOLD)) {
    const exp = Math.floor(n.e);
    const mant = n.div(Decimal.pow(10, exp)).toNumber().toFixed(decimals).replace(/\.?0+$/, '');
    return `${mant}e${exp}`;
  }
  let tier = Math.min(MAX_SUFFIX_IDX, Math.max(0, Math.floor(Math.floor(n.e) / 3)));
  let scaled = n.div(Decimal.pow(10, tier * 3));
  let numStr = scaled.toNumber().toFixed(decimals).replace(/\.?0+$/, '');
  if (numStr.startsWith('1000') && tier < MAX_SUFFIX_IDX) {
    tier += 1;
    scaled = n.div(Decimal.pow(10, tier * 3));
    numStr = scaled.toNumber().toFixed(decimals).replace(/\.?0+$/, '');
  }
  return `${numStr}${SUFFIXES[tier]}`;
}

export function formatWholeDecimal(value: DecimalSource): string {
  const d = toDecimal(value);
  return d.lt(1e3) ? String(Math.round(d.toNumber())) : formatDecimal(d, 1);
}

export { Decimal };
