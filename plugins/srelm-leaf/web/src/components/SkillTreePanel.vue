<template>
  <div
    ref="stageRef"
    :class="['skill-tree-stage', { dragging: isPanning }]"
    @pointerdown="onStagePointerDown"
    @pointermove="onStagePointerMove"
    @pointerup="onStagePointerUp"
    @pointercancel="onStagePointerUp"
    @wheel.prevent="onWheel"
  >
    <!-- Viewport Pan/Zoom Controls -->
    <div class="skill-tree-controls" @pointerdown.stop>
      <button class="hb-btn" type="button" title="缩小视图" @click="zoomBy(1 / 1.18)">-</button>
      <span style="font-family: var(--hb-font-mono); font-size: 12px; min-width: 44px; text-align: center;">
        {{ Math.round(scale * 100) }}%
      </span>
      <button class="hb-btn" type="button" title="放大视图" @click="zoomBy(1.18)">+</button>
      <button class="hb-btn" type="button" @click="resetView">居中复位</button>
    </div>

    <!-- Branch Legend -->
    <div class="skill-legend" @pointerdown.stop>
      <span v-for="b in BRANCH_LEGEND" :key="b.key" class="skill-legend-item">
        <span class="skill-legend-dot" :style="{ background: b.color }"></span>
        <span>{{ b.label }}</span>
      </span>
    </div>

    <!-- Transformed World Layer -->
    <div class="skill-tree-world" :style="worldStyle">
      <svg class="skill-tree-lines" width="2" height="2" viewBox="-1 -1 2 2">
        <path
          v-for="edge in edges"
          :key="edge.id"
          :d="edge.d"
          fill="none"
          :stroke="edge.unlocked ? edge.color : 'rgba(148, 161, 142, 0.25)'"
          :stroke-width="edge.unlocked ? 2.6 : 1.6"
          :stroke-dasharray="edge.unlocked ? undefined : '5 5'"
          stroke-linecap="round"
        />
      </svg>

      <!-- Center Hub: Hold 3s to End Shift -->
      <button
        type="button"
        :class="['skill-end-hub', { holding: holdActive }]"
        title="按住 3 秒触发下播结算"
        @pointerdown.stop="startHold"
        @pointerup="endHold"
        @pointerleave="cancelHold"
        @pointercancel="cancelHold"
      >
        <svg v-if="holdRatio > 0" class="skill-end-hub-ring" viewBox="0 0 90 90">
          <circle
            cx="45"
            cy="45"
            r="41"
            fill="none"
            stroke="#f4d078"
            stroke-width="4.5"
            stroke-linecap="round"
            :stroke-dasharray="HUB_CIRCUMFERENCE"
            :stroke-dashoffset="HUB_CIRCUMFERENCE * (1 - holdRatio)"
          />
        </svg>
        <span>下播</span>
        <span style="font-size: 10px; font-family: var(--hb-font-sans); opacity: 0.85; font-weight: 400;">
          {{ holdActive ? '长按中' : '长按3秒' }}
        </span>
      </button>

      <!-- 25 Skill Specimen Medallions -->
      <button
        v-for="vm in nodeViewModels"
        :key="vm.id"
        :ref="(el) => setNodeRef(vm.id, el as HTMLElement | null)"
        type="button"
        :data-skill-id="vm.id"
        :class="[
          'skill-node-btn',
          {
            selected: selectedId === vm.id,
            locked: !vm.unlocked,
            affordable: vm.unlocked && !vm.maxed && vm.affordable,
            maxed: vm.maxed,
          },
        ]"
        :style="{
          left: `${vm.wx}px`,
          top: `${vm.wy}px`,
          '--node-color': vm.color,
        }"
        @pointerdown.stop
        @mouseenter="hoveredId = vm.id"
        @mouseleave="if (hoveredId === vm.id) hoveredId = null;"
        @click="onClickNode(vm.def)"
      >
        <div class="skill-node-medallion">
          <svg class="skill-node-ring" viewBox="0 0 64 64">
            <circle
              cx="32"
              cy="32"
              r="29"
              fill="none"
              stroke="rgba(255,255,255,0.08)"
              stroke-width="3"
            />
            <circle
              v-if="vm.progress > 0"
              cx="32"
              cy="32"
              r="29"
              fill="none"
              :stroke="vm.maxed ? '#f4d078' : vm.color"
              stroke-width="3"
              stroke-linecap="round"
              :stroke-dasharray="NODE_CIRCUMFERENCE"
              :stroke-dashoffset="NODE_CIRCUMFERENCE * (1 - vm.progress)"
            />
          </svg>
          <span class="skill-node-title">{{ vm.meta.name }}</span>
          <span class="skill-node-lv">{{ vm.maxed ? 'MAX' : `${vm.lv}/${vm.def.maxLevel}` }}</span>
        </div>
      </button>
    </div>

    <!-- Specimen Detail Monograph Card -->
    <div v-if="activeNode" class="hb-card hb-tape skill-detail-card" @pointerdown.stop>
      <div style="display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 6px;">
        <div style="display: flex; align-items: center; gap: 8px;">
          <span
            style="width: 10px; height: 10px; border-radius: 50%; flex: none;"
            :style="{ background: activeNode.color }"
          ></span>
          <strong style="font-family: var(--hb-font-serif); font-size: 16px; color: var(--hb-ink);">
            {{ activeNode.meta.name }}
          </strong>
          <span style="font-family: var(--hb-font-mono); font-size: 12px; color: var(--hb-ink-dim);">
            Lv.{{ activeNode.lv }}/{{ activeNode.def.maxLevel }}
          </span>
        </div>
        <span class="hb-stamp">{{ activeNode.branchLabel }}</span>
      </div>

      <p style="margin: 0 0 8px; font-size: 13px; color: var(--hb-ink-soft); line-height: 1.45;">
        {{ activeNode.meta.desc }}
      </p>

      <div style="font-size: 12px; display: flex; flex-direction: column; gap: 4px; margin-bottom: 10px;">
        <div>
          <span style="color: var(--hb-ink-dim);">当前效果：</span>
          <span style="color: var(--hb-ink); font-family: var(--hb-font-mono);">
            {{ activeNode.meta.effectText(activeNode.lv, activeNode.def) }}
          </span>
        </div>
        <div v-if="!activeNode.maxed">
          <span style="color: var(--hb-ink-dim);">下一级：</span>
          <span style="color: var(--hb-gold-bright); font-family: var(--hb-font-mono);">
            {{ activeNode.meta.nextText(activeNode.lv, activeNode.def) }}
          </span>
        </div>
        <div v-if="!activeNode.unlocked && activeNode.missing.length > 0" style="color: #f3a196;">
          前置要求：{{ activeNode.missingText }}
        </div>
      </div>

      <div style="display: flex; align-items: center; justify-content: space-between; gap: 10px;">
        <span style="font-family: var(--hb-font-mono); font-size: 13px;" :style="{ color: activeNode.affordable ? 'var(--hb-gold-bright)' : 'var(--hb-ink-dim)' }">
          {{ activeNode.costText }}
        </span>
        <button
          class="hb-btn hb-btn-brass"
          type="button"
          :disabled="!activeNode.unlocked || activeNode.maxed || !activeNode.affordable"
          @click="onClickNode(activeNode.def)"
        >
          {{ activeNode.maxed ? '已满级' : activeNode.unlocked ? '研习升级' : '未解锁' }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { formatWholeDecimal } from '../game/decimal';
import type { LeafEngine } from '../game/engine';
import { saveToStorage } from '../game/save';
import {
  buySkill,
  getSkillLevel,
  isSkillUnlocked,
  missingRequirements,
  progressState,
  SKILL_METAS,
  SkillDef,
  skillCost,
  SKILLS,
  TREE_BOUNDS,
  TREE_NODES,
  usesPpCurrency,
} from '../game/skills';
import { registerSkillNodeSpotGetter, uiState } from '../game/uiBridge';

const props = defineProps<{
  engine: LeafEngine;
}>();

const WORLD_SCALE = 1.65;
const NODE_CIRCUMFERENCE = 2 * Math.PI * 29;
const HUB_CIRCUMFERENCE = 2 * Math.PI * 41;
const HOLD_DURATION_MS = 3000;

type BranchKey = 'pickup' | 'lush' | 'gold' | 'bag';

const BRANCH_META: Record<BranchKey, { label: string; color: string }> = {
  pickup: { label: '拾取系', color: '#6fb8a6' },
  lush: { label: '繁茂系', color: '#8dc46e' },
  gold: { label: '黄金系', color: '#e3b452' },
  bag: { label: '袋子系', color: '#d47b5a' },
};

const BRANCH_LEGEND = (Object.keys(BRANCH_META) as BranchKey[]).map((key) => ({
  key,
  ...BRANCH_META[key],
}));

const SKILL_BRANCH_MAP: Record<string, BranchKey> = {
  agility: 'pickup',
  repeat: 'pickup',
  strength: 'pickup',
  charged: 'pickup',
  chain: 'pickup',
  volt: 'pickup',
  bomb: 'pickup',
  tnt: 'pickup',
  link: 'pickup',
  lush1: 'lush',
  lush2: 'lush',
  glean: 'lush',
  price1: 'gold',
  price2: 'gold',
  price3: 'gold',
  goldRate: 'gold',
  touch1: 'gold',
  touch2: 'gold',
  pure: 'gold',
  hazard: 'gold',
  bag: 'bag',
  seq: 'bag',
  degrade1: 'bag',
  degrade2: 'bag',
  pack: 'bag',
};

function branchOf(id: string): BranchKey {
  return SKILL_BRANCH_MAP[id] ?? 'pickup';
}

const stageRef = ref<HTMLElement | null>(null);
const nodeElMap = new Map<string, HTMLElement>();
function setNodeRef(id: string, el: HTMLElement | null) {
  if (el) {
    nodeElMap.set(id, el);
  } else {
    nodeElMap.delete(id);
  }
}

const panX = ref(0);
const panY = ref(0);
const scale = ref(0.88);
const isPanning = ref(false);
let dragStartX = 0;
let dragStartY = 0;
let panStartX = 0;
let panStartY = 0;

const hoveredId = ref<string | null>(null);
const selectedId = ref<string>('agility');

const worldStyle = computed(() => ({
  transform: `translate(${panX.value}px, ${panY.value}px) scale(${scale.value})`,
}));

const edges = computed(() => {
  void progressState.levels;
  const posById = new Map<string, { x: number; y: number }>();
  for (const n of TREE_NODES) {
    posById.set(n.id, { x: n.x * WORLD_SCALE, y: n.y * WORLD_SCALE });
  }
  const result: Array<{ id: string; d: string; unlocked: boolean; color: string }> = [];
  for (const node of TREE_NODES) {
    const to = posById.get(node.id)!;
    const branch = BRANCH_META[branchOf(node.id)];
    const reqs = node.def.requires ?? [];
    if (reqs.length === 0) {
      const mx = to.x * 0.5;
      const my = to.y * 0.5;
      result.push({
        id: `root->${node.id}`,
        d: `M 0 0 Q ${mx} ${my} ${to.x} ${to.y}`,
        unlocked: true,
        color: branch.color,
      });
      continue;
    }
    for (const req of reqs) {
      const from = posById.get(req.id) ?? { x: 0, y: 0 };
      const unlocked = getSkillLevel(req.id) >= req.level;
      const dx = to.x - from.x;
      const dy = to.y - from.y;
      const cx = (from.x + to.x) / 2 - dy * 0.1;
      const cy = (from.y + to.y) / 2 + dx * 0.1;
      result.push({
        id: `${req.id}->${node.id}`,
        d: `M ${from.x} ${from.y} Q ${cx} ${cy} ${to.x} ${to.y}`,
        unlocked,
        color: branch.color,
      });
    }
  }
  return result;
});

const baseNodeModels = computed(() => {
  return TREE_NODES.map((node) => {
    const lv = progressState.levels[node.id] ?? 0;
    const unlocked = isSkillUnlocked(node.def);
    const maxed = lv >= node.def.maxLevel;
    const cost = skillCost(node.def, lv);
    const bKey = branchOf(node.id);
    const bMeta = BRANCH_META[bKey];
    const missing = missingRequirements(node.def, getSkillLevel);
    const missingText = missing
      .map((req) => `${SKILL_METAS[req.id]?.name ?? req.id} Lv.${req.level}`)
      .join('、');
    const isPp = usesPpCurrency(node.def);
    const unit = isPp ? 'PP' : '金币';
    const costText = maxed ? '已达上限' : cost ? `消耗 ${formatWholeDecimal(cost)} ${unit}` : '不可升级';
    return {
      id: node.id,
      def: node.def,
      meta: SKILL_METAS[node.id],
      wx: node.x * WORLD_SCALE,
      wy: node.y * WORLD_SCALE,
      lv,
      maxed,
      unlocked,
      cost,
      isPp,
      progress: node.def.maxLevel > 0 ? lv / node.def.maxLevel : 1,
      color: bMeta.color,
      branchLabel: bMeta.label,
      missing,
      missingText,
      costText,
    };
  });
});

const affordableMap = computed(() => {
  const gold = progressState.gold;
  const pp = progressState.pp;
  const out: Record<string, boolean> = {};
  for (const item of baseNodeModels.value) {
    if (item.maxed || !item.cost) {
      out[item.id] = false;
    } else if (item.isPp) {
      out[item.id] = pp >= item.cost.toNumber();
    } else {
      out[item.id] = gold.gte(item.cost);
    }
  }
  return out;
});

const nodeViewModels = computed(() => {
  const aff = affordableMap.value;
  return baseNodeModels.value.map((item) => ({
    ...item,
    affordable: aff[item.id] ?? false,
  }));
});

const activeNode = computed(() => {
  const targetId = hoveredId.value ?? selectedId.value;
  const base = baseNodeModels.value.find((n) => n.id === targetId) ?? baseNodeModels.value[0] ?? null;
  if (!base) return null;
  return {
    ...base,
    affordable: affordableMap.value[base.id] ?? false,
  };
});

function onClickNode(def: SkillDef) {
  selectedId.value = def.id;
  if (!isSkillUnlocked(def)) {
    props.engine.playUiSfx('lock');
    return;
  }
  const lv = getSkillLevel(def.id);
  if (lv >= def.maxLevel) return;

  const unlockedBefore = new Map<string, boolean>();
  for (const s of Object.values(SKILLS)) {
    unlockedBefore.set(s.id, isSkillUnlocked(s));
  }

  if (buySkill(def)) {
    props.engine.playUiSfx('purchase');
    for (const s of Object.values(SKILLS)) {
      if (!unlockedBefore.get(s.id) && isSkillUnlocked(s)) {
        props.engine.playUiSfx('unlock');
        break;
      }
    }
    saveToStorage();
  } else {
    props.engine.playUiSfx('warning');
  }
}

function resetView() {
  const el = stageRef.value;
  if (!el) return;
  const w = el.clientWidth;
  const h = el.clientHeight;
  const bw = (TREE_BOUNDS.maxX - TREE_BOUNDS.minX) * WORLD_SCALE + 160;
  const bh = (TREE_BOUNDS.maxY - TREE_BOUNDS.minY) * WORLD_SCALE + 180;
  const fit = Math.min(w / Math.max(1, bw), h / Math.max(1, bh));
  const nextScale = Math.max(0.48, Math.min(1.15, fit));
  const cx = ((TREE_BOUNDS.minX + TREE_BOUNDS.maxX) / 2) * WORLD_SCALE;
  const cy = ((TREE_BOUNDS.minY + TREE_BOUNDS.maxY) / 2) * WORLD_SCALE;
  scale.value = nextScale;
  panX.value = w / 2 - cx * nextScale;
  panY.value = h / 2 - cy * nextScale;
}

function zoomBy(factor: number, cx?: number, cy?: number) {
  const el = stageRef.value;
  const rect = el?.getBoundingClientRect();
  const pivotX = cx ?? (rect ? rect.width / 2 : 0);
  const pivotY = cy ?? (rect ? rect.height / 2 : 0);
  const prev = scale.value;
  const next = Math.max(0.45, Math.min(1.85, prev * factor));
  if (next === prev) return;
  const worldX = (pivotX - panX.value) / prev;
  const worldY = (pivotY - panY.value) / prev;
  scale.value = next;
  panX.value = pivotX - worldX * next;
  panY.value = pivotY - worldY * next;
}

function onWheel(e: WheelEvent) {
  const el = stageRef.value;
  if (!el) return;
  const rect = el.getBoundingClientRect();
  const factor = e.deltaY < 0 ? 1.12 : 1 / 1.12;
  zoomBy(factor, e.clientX - rect.left, e.clientY - rect.top);
}

function onStagePointerDown(e: PointerEvent) {
  if (e.button !== 0) return;
  isPanning.value = true;
  dragStartX = e.clientX;
  dragStartY = e.clientY;
  panStartX = panX.value;
  panStartY = panY.value;
  (e.currentTarget as HTMLElement)?.setPointerCapture?.(e.pointerId);
}

function onStagePointerMove(e: PointerEvent) {
  if (!isPanning.value) return;
  panX.value = panStartX + (e.clientX - dragStartX);
  panY.value = panStartY + (e.clientY - dragStartY);
}

function onStagePointerUp(e: PointerEvent) {
  if (!isPanning.value) return;
  isPanning.value = false;
  (e.currentTarget as HTMLElement)?.releasePointerCapture?.(e.pointerId);
}

// 3-second Hold End Shift Stamp
const holdActive = ref(false);
const holdRatio = ref(0);
let holdRaf = 0;
let holdStartMs = 0;

function tickHold() {
  if (!holdActive.value) return;
  const elapsed = performance.now() - holdStartMs;
  holdRatio.value = Math.min(1, elapsed / HOLD_DURATION_MS);
  if (elapsed >= HOLD_DURATION_MS) {
    holdActive.value = false;
    holdRatio.value = 0;
    uiState.endShiftModalOpen = true;
    return;
  }
  holdRaf = requestAnimationFrame(tickHold);
}

function startHold(e: PointerEvent) {
  if (e.button !== 0 || uiState.endShiftModalOpen) return;
  holdActive.value = true;
  holdStartMs = performance.now();
  holdRatio.value = 0;
  props.engine.playUiSfx('warning');
  cancelAnimationFrame(holdRaf);
  holdRaf = requestAnimationFrame(tickHold);
}

function endHold() {
  if (!holdActive.value) return;
  const done = performance.now() - holdStartMs >= HOLD_DURATION_MS;
  holdActive.value = false;
  holdRatio.value = 0;
  cancelAnimationFrame(holdRaf);
  if (done) {
    uiState.endShiftModalOpen = true;
  }
}

function cancelHold() {
  if (!holdActive.value) return;
  holdActive.value = false;
  holdRatio.value = 0;
  cancelAnimationFrame(holdRaf);
}

onMounted(() => {
  requestAnimationFrame(resetView);
  registerSkillNodeSpotGetter((id: string) => {
    const el = nodeElMap.get(id);
    if (!el) return null;
    const rect = el.getBoundingClientRect();
    if (rect.width === 0 && rect.height === 0) return null;
    return {
      x: rect.left + rect.width / 2,
      y: rect.top + rect.height / 2,
      r: 58,
    };
  });
});

onUnmounted(() => {
  cancelAnimationFrame(holdRaf);
  registerSkillNodeSpotGetter(null);
});
</script>
