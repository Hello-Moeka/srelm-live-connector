import { reactive } from 'vue';
import { Decimal, DecimalSource, toDecimal } from './decimal';

export interface SkillReq {
  id: string;
  level: number;
}

export interface SkillDef {
  id: string;
  costCurve?: 'exponential' | 'linear' | 'table';
  baseCost?: number;
  costMult?: number;
  costTable?: number[];
  valCurve?: 'linear' | 'exponential' | 'table';
  baseVal?: number;
  valStep?: number;
  valMult?: number;
  valTable?: number[];
  maxLevel: number;
  requires?: SkillReq[];
}

export interface SkillMeta {
  id: string;
  name: string;
  desc: string;
  effectText: (lv: number, def?: SkillDef) => string;
  nextText: (lv: number, def?: SkillDef) => string;
}

export interface SkillNodeLayout {
  id: string;
  def: SkillDef;
  x: number;
  y: number;
}

export const ROOT_IDS = ['agility', 'lush1', 'price1', 'bag'];
export const DEGRADE_RATE = 0.5;
export const THEME_GOLD = 16765514; // #ffd24a

export function hasRequirements(def: SkillDef, getLevel: (id: string) => number): boolean {
  if (!def.requires || def.requires.length === 0) return true;
  return def.requires.every((req) => (getLevel(req.id) ?? 0) >= req.level);
}

export function missingRequirements(def: SkillDef, getLevel: (id: string) => number): SkillReq[] {
  return def.requires ? def.requires.filter((req) => (getLevel(req.id) ?? 0) < req.level) : [];
}

export function skillCost(def: SkillDef, level: number): Decimal | null {
  if (level < 0 || level >= def.maxLevel) return null;
  const curve = def.costCurve ?? 'exponential';
  if (curve === 'table') {
    const v = def.costTable?.[level];
    return v === undefined ? null : toDecimal(v);
  }
  const base = toDecimal(def.baseCost ?? 0);
  if (curve === 'linear') {
    const mult = toDecimal(def.costMult ?? 0);
    return base.add(mult.mul(level));
  }
  const mult = toDecimal(def.costMult ?? 1);
  return base.mul(mult.pow(level));
}

export function skillValue(def: SkillDef, level: number): Decimal {
  const clamped = Math.max(0, Math.min(level, def.maxLevel));
  const curve = def.valCurve ?? 'linear';
  if (curve === 'table') {
    const v = def.valTable?.[clamped];
    return v === undefined ? new Decimal(0) : toDecimal(v);
  }
  const base = toDecimal(def.baseVal ?? 0);
  if (curve === 'linear') {
    const step = toDecimal(def.valStep ?? 0);
    return base.add(step.mul(clamped));
  }
  const mult = toDecimal(def.valMult ?? 1);
  return base.mul(mult.pow(clamped));
}

function ppParams(shiftCount: number) {
  return shiftCount < 12
    ? { base: 800, growth: 1.31, stepDown: 0.01, floor: 1.26 }
    : { base: 800, growth: 1.1, stepDown: 0.008, floor: 1.06 };
}

export function calcPpThreshold(shiftCount: number, shiftPpEarned: number): Decimal {
  const { base, growth, stepDown, floor } = ppParams(shiftCount);
  const g = Math.max(floor, growth - stepDown * shiftPpEarned);
  return new Decimal(base).mul(Decimal.pow(g, shiftPpEarned));
}

function expLinear(
  id: string,
  baseCost: number,
  costMult: number,
  baseVal: number,
  valStep: number,
  maxLevel: number,
  requires?: SkillReq[]
): SkillDef {
  return {
    id,
    costCurve: 'exponential',
    baseCost,
    costMult,
    valCurve: 'linear',
    baseVal,
    valStep,
    maxLevel,
    ...(requires ? { requires } : {}),
  };
}

function tableSkill(
  id: string,
  costTable: number[],
  valTable: number[],
  maxLevel: number,
  requires?: SkillReq[]
): SkillDef {
  return {
    id,
    costCurve: 'table',
    costTable,
    valCurve: 'table',
    valTable,
    maxLevel,
    ...(requires ? { requires } : {}),
  };
}

function expExp(
  id: string,
  baseCost: number,
  costMult: number,
  valMult: number,
  maxLevel: number,
  requires?: SkillReq[]
): SkillDef {
  return {
    id,
    costCurve: 'exponential',
    baseCost,
    costMult,
    valCurve: 'exponential',
    baseVal: 1,
    valMult,
    maxLevel,
    ...(requires ? { requires } : {}),
  };
}

function unlockOne(id: string, baseCost: number, requires?: SkillReq[]): SkillDef {
  return expLinear(id, baseCost, 1, 0, 1, 1, requires);
}

const agilityDef = expLinear('agility', 10, 1.3, 2, 0.5, 50);
const repeatDef = unlockOne('repeat', 50, [{ id: 'agility', level: 1 }]);
const strengthDef = expLinear('strength', 50, 1.45, 1, 1, 25, [{ id: 'agility', level: 3 }]);
const chargedDef = expLinear('charged', 2000, 2.2, 0, 0.01, 5, [{ id: 'agility', level: 5 }]);
const chainDef = tableSkill(
  'chain',
  [5000, 13000, 34000, 88000, 230000, 600000],
  [4, 5, 6, 8, 10, 12, 16],
  6,
  [{ id: 'charged', level: 1 }]
);
const voltDef = tableSkill(
  'volt',
  [15000, 42000, 118000, 330000, 920000, 2600000, 7300000],
  [1, 2, 3, 4, 5, 6, 7, 8],
  7,
  [{ id: 'chain', level: 2 }]
);
const bombDef = expLinear('bomb', 3000, 2.2, 0, 0.01, 5, [{ id: 'charged', level: 1 }]);
const tntDef = tableSkill(
  'tnt',
  [20000, 48000, 115000, 276000, 660000, 1580000, 3800000, 9100000, 22000000, 52000000, 126000000],
  [4, 9, 16, 25, 36, 49, 64, 81, 100, 121, 144, 144],
  11,
  [{ id: 'bomb', level: 1 }]
);
const linkDef = unlockOne('link', 50000000, [{ id: 'volt', level: 2 }]);

const lush1Def = tableSkill('lush1', [1, 2, 5, 10], [10, 20, 50, 100, 200], 4);
const lush2Def = expExp('lush2', 40, 1.28, 1.145, 56, [{ id: 'lush1', level: 2 }]);
const gleanDef = expLinear('glean', 2000, 2, 0, 0.05, 20, [{ id: 'lush1', level: 3 }]);

const price1Def = expLinear('price1', 400, 1.55, 1, 0.25, 20);
const price2Def = expLinear('price2', 50000, 1.75, 1, 0.3, 16, [{ id: 'price1', level: 5 }]);
const price3Def = expExp('price3', 600000, 1.85, 1.12, 16, [{ id: 'price2', level: 5 }]);
const goldRateDef = expLinear('goldRate', 100000, 2.5, 0, 0.0025, 5, [{ id: 'price1', level: 10 }]);
const touch1Def = tableSkill(
  'touch1',
  [500000, 1100000, 2420000, 5300000],
  [0, 0.25, 0.5, 0.75, 1],
  4,
  [{ id: 'goldRate', level: 2 }]
);
const touch2Def = tableSkill(
  'touch2',
  [200000, 400000, 800000, 1600000, 3200000, 6400000, 12800000, 25600000],
  [4, 6, 9, 12, 16, 20, 25, 30, 30],
  8,
  [{ id: 'touch1', level: 1 }]
);
const pureDef = expLinear('pure', 800000, 2.2, 1, 0.4, 5, [{ id: 'goldRate', level: 3 }]);
const hazardDef = unlockOne('hazard', 50000000, [{ id: 'goldRate', level: 3 }]);

const bagDef = tableSkill('bag', [3000, 8000, 20000, 100000], [50, 100, 200, 500, 1000], 4);
const seqDef = tableSkill('seq', [6000, 20000, 50000, 100000, 200000], [6, 5, 4, 3, 2, 1], 5, [
  { id: 'bag', level: 1 },
]);
const degrade1Def = tableSkill(
  'degrade1',
  [20000, 44000, 97000, 213000, 470000],
  [12, 10, 8, 6, 4, 2],
  5,
  [{ id: 'seq', level: 3 }]
);
const degrade2Def = tableSkill(
  'degrade2',
  [100000, 260000, 680000, 1760000, 4600000],
  [1, 2, 4, 8, 16, 32],
  5,
  [{ id: 'degrade1', level: 2 }]
);
const packDef = unlockOne('pack', 50000, [{ id: 'bag', level: 2 }]);

export const SKILLS: Record<string, SkillDef> = {
  agility: agilityDef,
  repeat: repeatDef,
  strength: strengthDef,
  charged: chargedDef,
  chain: chainDef,
  volt: voltDef,
  bomb: bombDef,
  tnt: tntDef,
  link: linkDef,
  lush1: lush1Def,
  lush2: lush2Def,
  glean: gleanDef,
  price1: price1Def,
  price2: price2Def,
  price3: price3Def,
  goldRate: goldRateDef,
  touch1: touch1Def,
  touch2: touch2Def,
  pure: pureDef,
  hazard: hazardDef,
  bag: bagDef,
  seq: seqDef,
  degrade1: degrade1Def,
  degrade2: degrade2Def,
  pack: packDef,
};

export interface PlayerProgress {
  gold: Decimal;
  pp: number;
  ppProgress: Decimal;
  shiftCount: number;
  shiftPpEarned: number;
  peakIncomeRate: Decimal;
  levels: Record<string, number>;
  unlockedMax: Record<string, number>;
  unlocks: Record<string, boolean>;
  stats: {
    lifetimeGold: Decimal;
    lifetimeLeaves: number;
    lifetimePp: number;
    shiftGold: Decimal;
  };
}

export const progressState = reactive<PlayerProgress>({
  gold: new Decimal(0),
  pp: 0,
  ppProgress: new Decimal(0),
  shiftCount: 0,
  shiftPpEarned: 0,
  peakIncomeRate: new Decimal(0),
  levels: reactive(Object.fromEntries(Object.keys(SKILLS).map((k) => [k, 0]))),
  unlockedMax: reactive(Object.fromEntries(Object.keys(SKILLS).map((k) => [k, 0]))),
  unlocks: reactive({ autoPick: true }),
  stats: reactive({
    lifetimeGold: new Decimal(0),
    lifetimeLeaves: 0,
    lifetimePp: 0,
    shiftGold: new Decimal(0),
  }),
});

export function getSkillLevel(id: string): number {
  return progressState.levels[id] ?? 0;
}

export function getSkillValue(id: string): Decimal {
  const def = SKILLS[id];
  return def ? skillValue(def, getSkillLevel(id)) : new Decimal(0);
}

export function usesPpCurrency(_def: SkillDef): boolean {
  return false;
}

export function canAffordSkill(def: SkillDef): boolean {
  if (!hasRequirements(def, getSkillLevel)) return false;
  const cost = skillCost(def, getSkillLevel(def.id));
  if (cost === null) return false;
  return usesPpCurrency(def) ? progressState.pp >= cost.toNumber() : progressState.gold.gte(cost);
}

export function isSkillUnlocked(def: SkillDef): boolean {
  return hasRequirements(def, getSkillLevel);
}

export function buySkill(def: SkillDef): boolean {
  const curLv = getSkillLevel(def.id);
  if (!hasRequirements(def, getSkillLevel)) return false;
  const cost = skillCost(def, curLv);
  if (cost === null) return false;
  if (usesPpCurrency(def)) {
    if (progressState.pp < cost.toNumber()) return false;
    progressState.pp -= cost.toNumber();
  } else {
    if (progressState.gold.lt(cost)) return false;
    progressState.gold = progressState.gold.sub(cost);
  }
  progressState.levels[def.id] = curLv + 1;
  if ((progressState.unlockedMax[def.id] ?? 0) < curLv + 1) {
    progressState.unlockedMax[def.id] = curLv + 1;
  }
  return true;
}

export function getPickupSpeed(): number {
  return Math.min(getSkillValue('agility').toNumber(), 30);
}

export function getPickupStrength(): number {
  return Math.min(Math.max(1, Math.round(getSkillValue('strength').toNumber())), 60);
}

export function hasContinuousPickup(): boolean {
  return (progressState.levels.repeat ?? 0) > 0;
}

export function getLushMultiplier(): number {
  const val = getSkillValue('lush1').mul(getSkillValue('lush2')).toNumber();
  return Math.max(1, val);
}

export function getBagCapacity(): number {
  return Math.max(50, Math.round(getSkillValue('bag').toNumber()));
}

export function getSeqLength(): number {
  return Math.max(1, Math.round(getSkillValue('seq').toNumber()));
}

export function addGold(amount: DecimalSource): void {
  const d = toDecimal(amount);
  if (d.lte(0)) return;
  progressState.gold = progressState.gold.add(d);
  progressState.stats.lifetimeGold = progressState.stats.lifetimeGold.add(d);
  progressState.stats.shiftGold = progressState.stats.shiftGold.add(d);
}

export function addPpProgress(amount: DecimalSource): void {
  const d = toDecimal(amount);
  if (d.lte(0)) return;
  progressState.ppProgress = progressState.ppProgress.add(d);
  let need = getNextPpThreshold();
  while (progressState.ppProgress.gte(need)) {
    progressState.ppProgress = progressState.ppProgress.sub(need);
    progressState.pp += 1;
    progressState.shiftPpEarned += 1;
    progressState.stats.lifetimePp += 1;
    need = getNextPpThreshold();
  }
}

export function getNextPpThreshold(): Decimal {
  return calcPpThreshold(progressState.shiftCount, progressState.shiftPpEarned);
}

export function tableValAt(def: SkillDef, lv: number): number {
  const t = def.valTable;
  if (!t || t.length === 0) return 0;
  return Number(t[Math.max(0, Math.min(lv, t.length - 1))]);
}

export function tableValPair(def: SkillDef, lv: number): [number, number] | null {
  if (!def.valTable || lv >= def.maxLevel) return null;
  return [tableValAt(def, lv), tableValAt(def, lv + 1)];
}

export const SKILL_METAS: Record<string, SkillMeta> = {
  agility: {
    id: 'agility',
    name: '敏捷',
    desc: '提升捡叶子的速度',
    effectText: (lv) => `${(2 + lv * 0.6).toFixed(2)} 次/秒`,
    nextText: (lv) => `${(2 + lv * 0.6).toFixed(2)} → ${(2 + (lv + 1) * 0.6).toFixed(2)} 次/秒`,
  },
  repeat: {
    id: 'repeat',
    name: '连续',
    desc: '按住鼠标可以连续捡叶子',
    effectText: (lv) => (lv > 0 ? '已解锁' : '未解锁'),
    nextText: (lv) => (lv > 0 ? '已解锁' : '未解锁 → 已解锁'),
  },
  strength: {
    id: 'strength',
    name: '力量',
    desc: '提升每次抓取的叶子数',
    effectText: (lv) => `${lv + 1} 片/次`,
    nextText: (lv) => `${lv + 1}片 → ${lv + 2}片/次`,
  },
  charged: {
    id: 'charged',
    name: '闪电',
    desc: '闪电叶子的出现概率',
    effectText: (lv) => `${lv}%`,
    nextText: (lv) => `${lv}% → ${lv + 1}%`,
  },
  chain: {
    id: 'chain',
    name: '低阻',
    desc: '提升闪电连锁的数量',
    effectText: (lv) => `${tableValAt(chainDef, lv)} 个`,
    nextText: (lv) => {
      const p = tableValPair(chainDef, lv);
      return p ? `${p[0]} → ${p[1]} 个` : `${tableValAt(chainDef, chainDef.maxLevel)} 个`;
    },
  },
  volt: {
    id: 'volt',
    name: '高压',
    desc: '大幅提升闪电命中的数量',
    effectText: (lv) => `${tableValAt(voltDef, lv)} 片`,
    nextText: (lv) => {
      const p = tableValPair(voltDef, lv);
      return p ? `${p[0]} → ${p[1]} 片` : `${tableValAt(voltDef, voltDef.maxLevel)} 片`;
    },
  },
  bomb: {
    id: 'bomb',
    name: '爆炸',
    desc: '爆炸叶子的出现概率',
    effectText: (lv) => `${lv}%`,
    nextText: (lv) => `${lv}% → ${lv + 1}%`,
  },
  tnt: {
    id: 'tnt',
    name: 'TNT',
    desc: '提升爆炸半径',
    effectText: (lv) => `${tableValAt(tntDef, lv)} 片`,
    nextText: (lv) => {
      const p = tableValPair(tntDef, lv);
      return p ? `${p[0]} → ${p[1]} 片` : `${tableValAt(tntDef, tntDef.maxLevel)} 片`;
    },
  },
  link: {
    id: 'link',
    name: '电爆',
    desc: '闪电与爆炸可以互相触发',
    effectText: (lv) => (lv > 0 ? `链式 +${lv * 15}%` : '未解锁'),
    nextText: (lv) => (lv > 0 ? `+${lv * 15}% → +${(lv + 1) * 15}%` : '未解锁 → 链式 +15%'),
  },
  lush1: {
    id: 'lush1',
    name: '茂盛 I',
    desc: '观众礼物能产生更多叶子',
    effectText: (lv) => `${tableValAt(lush1Def, lv)} 叶/元`,
    nextText: (lv) => {
      const p = tableValPair(lush1Def, lv);
      return p ? `${p[0]} → ${p[1]} 叶/元` : `${tableValAt(lush1Def, lush1Def.maxLevel)} 叶/元`;
    },
  },
  lush2: {
    id: 'lush2',
    name: '茂盛 II',
    desc: '观众礼物能产生更多叶子',
    effectText: (lv) => `×${(1.145 ** lv).toFixed(2)}`,
    nextText: (lv) => `×${(1.145 ** lv).toFixed(2)} → ×${(1.145 ** (lv + 1)).toFixed(2)}`,
  },
  glean: {
    id: 'glean',
    name: '拾遗',
    desc: '捡叶子时有概率额外获得叶子',
    effectText: (lv) => `${lv * 5}%`,
    nextText: (lv) => `${lv * 5}% → ${(lv + 1) * 5}%`,
  },
  price1: {
    id: 'price1',
    name: '叶价 I',
    desc: '每片叶子的基础金币价值',
    effectText: (lv) => `${(1 + lv * 0.25).toFixed(2)} 金/叶`,
    nextText: (lv) => `${(1 + lv * 0.25).toFixed(2)} → ${(1 + (lv + 1) * 0.25).toFixed(2)} 金/叶`,
  },
  price2: {
    id: 'price2',
    name: '叶价 II',
    desc: '每袋叶子能够获得更多金币',
    effectText: (lv) => `×${(1 + lv * 0.3).toFixed(2)}`,
    nextText: (lv) => `×${(1 + lv * 0.3).toFixed(2)} → ×${(1 + (lv + 1) * 0.3).toFixed(2)}`,
  },
  price3: {
    id: 'price3',
    name: '叶价 III',
    desc: '叶子更加值钱',
    effectText: (lv) => `×${(1.12 ** lv).toFixed(2)}`,
    nextText: (lv) => `×${(1.12 ** lv).toFixed(2)} → ×${(1.12 ** (lv + 1)).toFixed(2)}`,
  },
  goldRate: {
    id: 'goldRate',
    name: '金叶',
    desc: '黄金叶子的出现概率',
    effectText: (lv) => `${(lv * 0.25).toFixed(2)}%`,
    nextText: (lv) => `${(lv * 0.25).toFixed(2)}% → ${((lv + 1) * 0.25).toFixed(2)}%`,
  },
  touch1: {
    id: 'touch1',
    name: '点金 I',
    desc: '黄金会传染！',
    effectText: (lv) => `${(tableValAt(touch1Def, lv) ?? 0) * 100}%`,
    nextText: (lv) => {
      const p = tableValPair(touch1Def, lv);
      return p ? `${p[0] * 100}% → ${p[1] * 100}%` : '100%';
    },
  },
  touch2: {
    id: 'touch2',
    name: '点金 II',
    desc: '黄金传染更多叶子',
    effectText: (lv) => `${tableValAt(touch2Def, lv)} 片`,
    nextText: (lv) => {
      const p = tableValPair(touch2Def, lv);
      return p ? `${p[0]} → ${p[1]} 片` : `${tableValAt(touch2Def, touch2Def.maxLevel)} 片`;
    },
  },
  pure: {
    id: 'pure',
    name: '24K',
    desc: '金叶更值钱',
    effectText: (lv) => `×${(1 + lv * 0.4).toFixed(2)}`,
    nextText: (lv) => `×${(1 + lv * 0.4).toFixed(2)} → ×${(1 + (lv + 1) * 0.4).toFixed(2)}`,
  },
  hazard: {
    id: 'hazard',
    name: '危金',
    desc: '闪电与爆炸也能触发黄金叶子',
    effectText: (lv) => (lv > 0 ? '已解锁' : '未解锁'),
    nextText: (lv) => (lv > 0 ? '已解锁' : '未解锁 → 已解锁'),
  },
  bag: {
    id: 'bag',
    name: '大袋',
    desc: '提升袋子容量',
    effectText: (lv) => `${tableValAt(bagDef, lv)} 片`,
    nextText: (lv) => {
      const p = tableValPair(bagDef, lv);
      return p ? `${p[0]} → ${p[1]} 片` : `${tableValAt(bagDef, bagDef.maxLevel)} 片`;
    },
  },
  seq: {
    id: 'seq',
    name: '轻袋',
    desc: '简化袋子的回收操作',
    effectText: (lv) => `${tableValAt(seqDef, lv)} 键`,
    nextText: (lv) => {
      const p = tableValPair(seqDef, lv);
      return p ? `${p[0]} → ${p[1]} 键` : `${tableValAt(seqDef, seqDef.maxLevel)} 键`;
    },
  },
  degrade1: {
    id: 'degrade1',
    name: '降解 I',
    desc: '自动回收，但只有一半收益',
    effectText: (lv) => (lv > 0 ? `${tableValAt(degrade1Def, lv)} 秒` : '未解锁'),
    nextText: (lv) => {
      if (lv === 0) return `未解锁 → ${tableValAt(degrade1Def, 1)} 秒`;
      const p = tableValPair(degrade1Def, lv);
      return p ? `${p[0]} → ${p[1]} 秒` : `${tableValAt(degrade1Def, degrade1Def.maxLevel)} 秒`;
    },
  },
  degrade2: {
    id: 'degrade2',
    name: '降解 II',
    desc: '同时回收更多袋子',
    effectText: (lv) => `${tableValAt(degrade2Def, lv)} 个`,
    nextText: (lv) => {
      const p = tableValPair(degrade2Def, lv);
      return p ? `${p[0]} → ${p[1]} 个` : `${tableValAt(degrade2Def, degrade2Def.maxLevel)} 个`;
    },
  },
  pack: {
    id: 'pack',
    name: '扎袋',
    desc: '袋子满时自动打包',
    effectText: (lv) => (lv > 0 ? '已解锁' : '未解锁'),
    nextText: (lv) => (lv > 0 ? '已解锁' : '未解锁 → 已解锁'),
  },
};

const ROOT_RADIUS = 120;
const FALLBACK_X_OFFSET = 240;
const ROOT_DIRS: Record<string, { dx: number; dy: number }> = {
  agility: { dx: 0, dy: -1 },
  lush1: { dx: 0, dy: 1 },
  price1: { dx: -1, dy: 0 },
  bag: { dx: 1, dy: 0 },
};

export function computeSkillTreeLayout(): SkillNodeLayout[] {
  const all = Object.values(SKILLS);
  const pos = new Map<string, { x: number; y: number }>();
  const placed = new Set<string>();
  const lanes = new Map<string, number>();

  for (const id of ROOT_IDS) {
    const dir = ROOT_DIRS[id] ?? { dx: 0, dy: -1 };
    pos.set(id, { x: dir.dx * ROOT_RADIUS, y: dir.dy * ROOT_RADIUS });
    lanes.set(id, 0);
    placed.add(id);
  }

  const outDegree = new Map<string, number>();
  for (const def of all) {
    for (const req of def.requires ?? []) {
      outDegree.set(req.id, (outDegree.get(req.id) ?? 0) + 1);
    }
  }

  const orderWeight: Record<string, number> = { price2: -3, price3: -2, lush2: -1 };
  const laneHint: Record<string, number> = { bag: -1, seq: -1, degrade1: -1 };

  const collides = (x: number, y: number): boolean => {
    for (const id of placed) {
      const p = pos.get(id);
      if (p && Math.hypot(p.x - x, p.y - y) < 56) return true;
    }
    return false;
  };

  const placeChildren = (parentId: string, dir: { dx: number; dy: number }) => {
    const parentPos = pos.get(parentId);
    if (!parentPos) return;
    const children = all.filter(
      (def) => def.requires?.some((r) => r.id === parentId) && !placed.has(def.id)
    );
    children.sort((a, b) => {
      const wa = orderWeight[a.id] ?? 0;
      const wb = orderWeight[b.id] ?? 0;
      if (wa !== wb) return wa - wb;
      const da = outDegree.get(a.id) ?? 0;
      const db = outDegree.get(b.id) ?? 0;
      return db - da || (a.id < b.id ? -1 : 1);
    });

    const parentLane = lanes.get(parentId) ?? 0;
    const perpX = -dir.dy;
    const perpY = dir.dx;
    const atLane = (bx: number, by: number, lane: number) => ({
      x: bx + perpX * (lane - parentLane) * 72,
      y: by + perpY * (lane - parentLane) * 72,
    });

    children.forEach((child, idx) => {
      let lane: number;
      if (idx === 0) {
        lane = parentLane;
      } else {
        const hint = laneHint[child.id];
        lane = parentLane;
        const bx = parentPos.x + dir.dx * 88;
        const by = parentPos.y + dir.dy * 88;
        for (let step = 1; step < 64; step++) {
          const candidates =
            hint === undefined
              ? idx % 2 === 1
                ? [parentLane + step, parentLane - step]
                : [parentLane - step, parentLane + step]
              : [parentLane + hint * step];
          let found = false;
          for (const cand of candidates) {
            const p = atLane(bx, by, cand);
            if (!collides(p.x, p.y)) {
              lane = cand;
              found = true;
              break;
            }
          }
          if (found) break;
        }
      }
      const x = parentPos.x + dir.dx * 88 + perpX * (lane - parentLane) * 72;
      const y = parentPos.y + dir.dy * 88 + perpY * (lane - parentLane) * 72;
      pos.set(child.id, { x, y });
      lanes.set(child.id, lane);
      placed.add(child.id);
    });

    for (const child of children) {
      placeChildren(child.id, dir);
    }
  };

  for (const id of ROOT_IDS) {
    placeChildren(id, ROOT_DIRS[id] ?? { dx: 0, dy: -1 });
  }

  const unplaced = all.filter((d) => !placed.has(d.id));
  if (unplaced.length > 0) {
    let minX = Infinity;
    let maxY = -Infinity;
    for (const def of all) {
      const p = pos.get(def.id);
      if (p) {
        minX = Math.min(minX, p.x);
        maxY = Math.max(maxY, p.y);
      }
    }
    const baseX = (Number.isFinite(minX) ? minX : 0) - FALLBACK_X_OFFSET;
    const baseY = Number.isFinite(maxY) ? maxY : 0;
    unplaced.sort((a, b) => (a.id < b.id ? -1 : 1));
    unplaced.forEach((def, i) => {
      pos.set(def.id, { x: baseX, y: baseY + (i + 1) * (88 * 1.2) });
      placed.add(def.id);
    });
  }

  const out: SkillNodeLayout[] = [];
  for (const def of all) {
    const p = pos.get(def.id);
    if (p) out.push({ id: def.id, def, x: p.x, y: p.y });
  }
  return out.sort((a, b) => (a.id < b.id ? -1 : 1));
}

export function computeLayoutBounds(nodes: SkillNodeLayout[]) {
  if (nodes.length === 0) return null;
  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  for (const n of nodes) {
    minX = Math.min(minX, n.x - 25);
    minY = Math.min(minY, n.y - 25);
    maxX = Math.max(maxX, n.x + 25);
    maxY = Math.max(maxY, n.y + 25);
  }
  return { minX, minY, maxX, maxY };
}

export const TREE_NODES = computeSkillTreeLayout();
export const TREE_BOUNDS = computeLayoutBounds(TREE_NODES) ?? {
  minX: -200,
  minY: -200,
  maxX: 200,
  maxY: 200,
};

// Economy calculation helpers (exact match to original 1.2.1)
export type LeafKind = 'normal' | 'gold' | 'charged' | 'bomb';

export function rollInteger(val: number, rng = Math.random): number {
  if (val <= 0) return 0;
  const whole = Math.floor(val);
  const frac = val - whole;
  return whole + (rng() < frac ? 1 : 0);
}

export function hasLinkSkill(): boolean {
  return getSkillLevel('link') >= 1;
}

export function maxChainDepth(): number {
  return 14;
}

export function getPrice1(): Decimal {
  return getSkillValue('price1');
}

export function getPrice2(): Decimal {
  return getSkillValue('price2');
}

export function getPrice3(): Decimal {
  return getSkillValue('price3');
}

export function getPureMult(): Decimal {
  return getSkillValue('pure');
}

export function getLeafGoldValue(): Decimal {
  return getPrice1().mul(getPrice2()).mul(getPrice3());
}

export function getGoldLeafGoldValue(): Decimal {
  return getLeafGoldValue().mul(getPureMult());
}

export function calcCollectLeafReward(kind: LeafKind = 'normal'): {
  extraLeaves: number;
  gold: Decimal;
  pp: Decimal;
} {
  return {
    extraLeaves: Math.round(rollInteger(getSkillValue('glean').toNumber()) * 2),
    gold: kind === 'gold' ? getGoldLeafGoldValue() : new Decimal(0),
    pp: new Decimal(0),
  };
}

export function calcManualBagReward(leafCount: number): { gold: Decimal; pp: Decimal } {
  return {
    gold: new Decimal(leafCount).mul(getLeafGoldValue()),
    pp: new Decimal(0),
  };
}

export function calcAutoBagReward(leafCount: number): { gold: Decimal; pp: Decimal } {
  const r = calcManualBagReward(leafCount);
  return {
    gold: r.gold.mul(DEGRADE_RATE),
    pp: r.pp.mul(DEGRADE_RATE),
  };
}

export function calcThrowBagReward(): { gold: Decimal; pp: Decimal } {
  return {
    gold: new Decimal(0),
    pp: new Decimal(0),
  };
}

export function getChainTargets(): number {
  return Math.max(1, Math.round(getSkillValue('chain').toNumber()));
}

export function getVoltHits(): number {
  return Math.max(1, Math.round(getSkillValue('volt').toNumber()));
}

export function getTntCount(): number {
  return Math.max(1, Math.round(getSkillValue('tnt').toNumber()));
}

export function areaToRadius(count: number): number {
  return 24 * Math.sqrt(Math.max(1, count) / Math.PI);
}

export function getBombRadius(): number {
  return areaToRadius(getTntCount());
}

export function getBombTriggerChance(): number {
  return 1;
}

export function rollLeafKind(rng = Math.random): LeafKind {
  if (getSkillLevel('charged') >= 1 && rng() < getSkillValue('charged').toNumber()) return 'charged';
  if (getSkillLevel('bomb') >= 1 && rng() < getSkillValue('bomb').toNumber()) return 'bomb';
  if (getSkillLevel('goldRate') >= 1 && rng() < getSkillValue('goldRate').toNumber()) return 'gold';
  return 'normal';
}

export function hasTouch1(): boolean {
  return getSkillLevel('touch1') >= 1;
}

export function getTouch1Chance(): number {
  return getSkillValue('touch1').toNumber();
}

export function getTouch2Radius(): number {
  return areaToRadius(getSkillValue('touch2').toNumber());
}

export function hasHazardSkill(): boolean {
  return getSkillLevel('hazard') >= 1;
}

export function getHazardGoldChance(): number {
  return hasTouch1() ? getTouch1Chance() : getSkillValue('goldRate').toNumber();
}

export function getDegradeSeconds(): number {
  return getSkillLevel('degrade1') > 0 ? getSkillValue('degrade1').toNumber() : 0;
}

export function getDegradeConcurrency(): number {
  return Math.max(1, Math.round(getSkillValue('degrade2').toNumber()));
}

export function hasAutoPack(): boolean {
  return getSkillLevel('pack') >= 1;
}
