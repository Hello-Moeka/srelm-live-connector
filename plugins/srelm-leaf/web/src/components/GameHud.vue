<template>
  <div
    ref="hudLayerRef"
    :class="['hud-layer', { 'hud-editing': uiState.hudEditMode, 'hud-locked': uiState.hudLocked }]"
    :style="{ '--hud-font-scale': String(uiState.hudFontScale / 100) }"
  >
    <!-- Floating HUD Edit Toolbar -->
    <div
      v-if="uiState.hudEditMode"
      class="hud-edit-toolbar"
      data-testid="hud-edit-toolbar"
      @pointerdown.stop
    >
      <span class="hud-edit-title">拖拽卡片调整位置</span>
      <div class="hud-edit-scale-group">
        <button
          type="button"
          class="hb-btn hud-edit-btn"
          title="缩小 HUD 字体"
          @click="adjustFontScale(-5)"
        >-</button>
        <input
          :value="uiState.hudFontScale"
          type="range"
          :min="MIN_HUD_FONT_SCALE"
          :max="MAX_HUD_FONT_SCALE"
          step="5"
          class="hud-edit-slider"
          aria-label="HUD 字体大小"
          @input="onFontScaleInput"
        />
        <button
          type="button"
          class="hb-btn hud-edit-btn"
          title="放大 HUD 字体"
          @click="adjustFontScale(5)"
        >+</button>
        <span class="hud-edit-pct">{{ uiState.hudFontScale }}%</span>
      </div>
      <button type="button" class="hb-btn hud-edit-btn" @click="resetLayout">恢复默认</button>
      <button type="button" class="hb-btn hb-btn-brass hud-edit-btn" @click="finishEdit">完成</button>
    </div>

    <!-- Left Vernier Caliper Specimen Progress Card -->
    <div
      v-if="mode !== 'none' || uiState.hudEditMode"
      ref="progressRef"
      :class="['hud-progress-card', 'hud-draggable', { 'hud-dragging': draggingSlot === 'progress' }]"
      :style="slotStyle('progress')"
      data-testid="hud-card-progress"
      @pointerdown="onCardPointerDown('progress', $event)"
      @pointermove="onDragMove"
      @pointerup="endDrag"
      @pointercancel="endDrag"
    >
      <button
        v-if="!uiState.hudLocked && !uiState.hudEditMode"
        type="button"
        class="hud-drag-grip"
        title="按住拖动采录进度栏"
        aria-label="拖动采录进度栏"
        @pointerdown.stop="startDrag('progress', $event)"
        @pointermove="onDragMove"
        @pointerup="endDrag"
        @pointercancel="endDrag"
      >⋮⋮</button>
      <div class="hud-progress-head">
        <span class="hud-progress-title">本场标本采录</span>
        <span v-if="mode === 'bar' || mode === 'both' || mode === 'none'" class="hud-progress-pct">{{ pctText }}</span>
      </div>
      <div v-if="mode === 'bar' || mode === 'both' || mode === 'none'" class="hud-vernier-track">
        <div
          class="hud-vernier-fill"
          :style="{ transform: `scaleX(${Math.round(progressRatio * 1000) / 1000})` }"
        ></div>
        <div class="hud-vernier-ticks"></div>
      </div>
      <div v-if="mode === 'count' || mode === 'both'" class="hud-progress-counts">
        <span>已拾 {{ collectedText }}</span>
        <span class="pending">余 {{ remainingText }}</span>
      </div>
      <div class="hud-progress-pace" data-testid="hud-progress-pace">
        <span class="pace-speed" :title="avgSpeedTitle">近10分均速 {{ avgSpeedText }}</span>
        <span class="pace-eta" :title="etaTitle">预计 {{ etaText }}</span>
      </div>
    </div>

    <!-- Top-Right Specimen Ledger Gold + Srelm Status + Upgrade Button -->
    <div
      ref="topRightRef"
      :class="['hud-top-right', 'hud-draggable', { 'hud-dragging': draggingSlot === 'topRight' }]"
      :style="slotStyle('topRight')"
      data-testid="hud-card-topright"
      @pointerdown="onCardPointerDown('topRight', $event)"
      @pointermove="onDragMove"
      @pointerup="endDrag"
      @pointercancel="endDrag"
    >
      <div class="hud-gold-row">
        <button
          v-if="!uiState.hudLocked && !uiState.hudEditMode"
          type="button"
          class="hud-drag-grip hud-drag-grip-inline"
          title="按住拖动金币与操作栏"
          aria-label="拖动金币与操作栏"
          @pointerdown.stop="startDrag('topRight', $event)"
          @pointermove="onDragMove"
          @pointerup="endDrag"
          @pointercancel="endDrag"
        >⋮⋮</button>
        <div class="hud-gold-pill">
          <span
            ref="coinRef"
            :class="['hud-coin-emblem', { pulsing: isPulsing }]"
            aria-hidden="true"
          >叶</span>
          <span class="hud-gold-value">{{ goldText }}</span>
        </div>
      </div>

      <div class="hud-action-row">
        <span class="hud-srelm-badge" :title="srelmTitle">
          <span :class="['hud-srelm-dot', uiState.srelmStatus]"></span>
          <span>{{ srelmLabel }}</span>
        </span>

        <button
          class="hud-upgrade-btn"
          type="button"
          data-testid="toggle-upgrade-btn"
          @click="toggleUpgrade"
        >
          <span>{{ uiState.panelOpen ? '关闭图鉴' : '图鉴升级' }}</span>
          <span class="keycap">TAB</span>
        </button>
      </div>
    </div>

    <!-- Bottom-Left Intake Speedometer -->
    <div
      ref="intakeRef"
      :class="[
        'hud-intake-pill',
        'hud-draggable',
        {
          hidden: !uiState.intakeVisible && !uiState.hudEditMode,
          'hud-dragging': draggingSlot === 'intake',
        },
      ]"
      :style="slotStyle('intake')"
      data-testid="hud-card-intake"
      @pointerdown="onCardPointerDown('intake', $event)"
      @pointermove="onDragMove"
      @pointerup="endDrag"
      @pointercancel="endDrag"
    >
      <button
        v-if="!uiState.hudLocked && !uiState.hudEditMode"
        type="button"
        class="hud-drag-grip hud-drag-grip-inline"
        title="按住拖动拾取速率"
        aria-label="拖动拾取速率"
        @pointerdown.stop="startDrag('intake', $event)"
        @pointermove="onDragMove"
        @pointerup="endDrag"
        @pointercancel="endDrag"
      >⋮⋮</button>
      <span>{{ uiState.intakeRate.toFixed(1) }} /s</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { recordUserInteraction } from '../bridge/persistence';
import { formatWholeDecimal } from '../game/decimal';
import type { LeafEngine } from '../game/engine';
import { formatEtaDuration, formatLeafAvgSpeed } from '../game/pace';
import {
  getHudLayout,
  HudSlotKey,
  MAX_HUD_FONT_SCALE,
  MIN_HUD_FONT_SCALE,
  normalizeHudFontScale,
  resetHudLayout,
  setHudFontScale,
  setHudPosition,
} from '../game/settings';
import { progressState } from '../game/skills';
import { leafQueue } from '../game/state';
import {
  registerGoldSpotGetter,
  registerGoldTargetGetter,
  uiState,
} from '../game/uiBridge';

const SAFE_MARGIN = 8;

const props = defineProps<{
  engine: LeafEngine;
}>();

const hudLayerRef = ref<HTMLElement | null>(null);
const progressRef = ref<HTMLElement | null>(null);
const topRightRef = ref<HTMLElement | null>(null);
const intakeRef = ref<HTMLElement | null>(null);
const coinRef = ref<HTMLElement | null>(null);

const isPulsing = ref(false);
let pulseTimer: number | null = null;

const containerW = ref(1280);
const containerH = ref(720);
const draggingSlot = ref<HudSlotKey | null>(null);
const dragPx = ref<{ x: number; y: number } | null>(null);

let dragPointerId = -1;
let dragOffsetX = 0;
let dragOffsetY = 0;
let dragCaptureEl: HTMLElement | null = null;
let resizeObserver: ResizeObserver | null = null;

function elementForSlot(slot: HudSlotKey): HTMLElement | null {
  switch (slot) {
    case 'progress':
      return progressRef.value;
    case 'topRight':
      return topRightRef.value;
    case 'intake':
      return intakeRef.value;
  }
}

function measureContainer() {
  const layer = hudLayerRef.value;
  if (!layer) return;
  containerW.value = Math.max(1, layer.clientWidth || window.innerWidth || 1280);
  containerH.value = Math.max(1, layer.clientHeight || window.innerHeight || 720);
}

function clampLeftTop(slot: HudSlotKey, rawX: number, rawY: number): { x: number; y: number } {
  const el = elementForSlot(slot);
  const w = el?.offsetWidth ?? 0;
  const h = el?.offsetHeight ?? 0;
  const maxX = Math.max(SAFE_MARGIN, containerW.value - w - SAFE_MARGIN);
  const maxY = Math.max(SAFE_MARGIN, containerH.value - h - SAFE_MARGIN);
  return {
    x: Math.round(Math.max(SAFE_MARGIN, Math.min(maxX, rawX))),
    y: Math.round(Math.max(SAFE_MARGIN, Math.min(maxY, rawY))),
  };
}

function slotStyle(slot: HudSlotKey): Record<string, string> {
  if (draggingSlot.value === slot && dragPx.value) {
    return {
      left: `${dragPx.value.x}px`,
      top: `${dragPx.value.y}px`,
      right: 'auto',
      bottom: 'auto',
    };
  }
  const pos = uiState.hudLayout[slot];
  if (!pos) return {};
  const el = elementForSlot(slot);
  const w = el?.offsetWidth ?? 0;
  const h = el?.offsetHeight ?? 0;
  const availX = Math.max(0, containerW.value - w - SAFE_MARGIN * 2);
  const availY = Math.max(0, containerH.value - h - SAFE_MARGIN * 2);
  const left = Math.round(SAFE_MARGIN + pos.x * availX);
  const top = Math.round(SAFE_MARGIN + pos.y * availY);
  return {
    left: `${left}px`,
    top: `${top}px`,
    right: 'auto',
    bottom: 'auto',
  };
}

function onCardPointerDown(slot: HudSlotKey, e: PointerEvent) {
  if (!uiState.hudEditMode) return;
  e.stopPropagation();
  startDrag(slot, e);
}

function startDrag(slot: HudSlotKey, e: PointerEvent) {
  if (e.button !== 0 || uiState.hudLocked) return;
  const card = elementForSlot(slot);
  const layer = hudLayerRef.value;
  if (!card || !layer) return;
  measureContainer();
  e.stopPropagation();
  e.preventDefault();
  recordUserInteraction();

  const layerRect = layer.getBoundingClientRect();
  const cardRect = card.getBoundingClientRect();
  dragOffsetX = e.clientX - cardRect.left;
  dragOffsetY = e.clientY - cardRect.top;
  draggingSlot.value = slot;
  dragPointerId = e.pointerId;
  dragPx.value = clampLeftTop(slot, cardRect.left - layerRect.left, cardRect.top - layerRect.top);
  const captureTarget = e.currentTarget as HTMLElement | null;
  dragCaptureEl = captureTarget;
  captureTarget?.setPointerCapture?.(e.pointerId);
}

function onDragMove(e: PointerEvent) {
  const slot = draggingSlot.value;
  if (!slot || e.pointerId !== dragPointerId) return;
  const layer = hudLayerRef.value;
  if (!layer) return;
  e.stopPropagation();
  const layerRect = layer.getBoundingClientRect();
  dragPx.value = clampLeftTop(
    slot,
    e.clientX - layerRect.left - dragOffsetX,
    e.clientY - layerRect.top - dragOffsetY
  );
}

function endDrag(e: PointerEvent) {
  const slot = draggingSlot.value;
  if (!slot || e.pointerId !== dragPointerId) return;
  e.stopPropagation();
  dragCaptureEl?.releasePointerCapture?.(e.pointerId);
  dragCaptureEl = null;

  const px = dragPx.value;
  const el = elementForSlot(slot);
  if (px && el) {
    const w = el.offsetWidth;
    const h = el.offsetHeight;
    const availX = Math.max(1, containerW.value - w - SAFE_MARGIN * 2);
    const availY = Math.max(1, containerH.value - h - SAFE_MARGIN * 2);
    const nx = Math.max(0, Math.min(1, (px.x - SAFE_MARGIN) / availX));
    const ny = Math.max(0, Math.min(1, (px.y - SAFE_MARGIN) / availY));
    setHudPosition(slot, { x: nx, y: ny });
    uiState.hudLayout = getHudLayout();
  }
  draggingSlot.value = null;
  dragPx.value = null;
  dragPointerId = -1;
}

function adjustFontScale(delta: number) {
  const next = normalizeHudFontScale(uiState.hudFontScale + delta);
  setHudFontScale(next);
  uiState.hudFontScale = next;
  props.engine.playUiSfx('highlight');
}

function onFontScaleInput(e: Event) {
  const next = normalizeHudFontScale(Number((e.target as HTMLInputElement).value));
  setHudFontScale(next);
  uiState.hudFontScale = next;
}

function resetLayout() {
  resetHudLayout();
  uiState.hudLayout = getHudLayout();
  props.engine.playUiSfx('dialogue_blip');
}

function finishEdit() {
  props.engine.exitHudEditMode();
  props.engine.playUiSfx('menu_close');
}

watch(
  () => uiState.goldPulseSeq,
  (val) => {
    if (val <= 0 || isPulsing.value) return;
    isPulsing.value = true;
    pulseTimer = window.setTimeout(() => {
      isPulsing.value = false;
      pulseTimer = null;
    }, 260);
  }
);

const mode = computed(() => uiState.progressBarMode);
const goldText = computed(() => formatWholeDecimal(progressState.gold));
const remaining = computed(() => Math.max(0, leafQueue.state.onScreen + leafQueue.state.pending));
const total = computed(() => leafQueue.state.collected + remaining.value);
const progressRatio = computed(() => (total.value > 0 ? Math.min(1, leafQueue.state.collected / total.value) : 0));
const pctText = computed(() => `${Math.round(progressRatio.value * 100)}%`);
const collectedText = computed(() => formatWholeDecimal(leafQueue.state.collected));
const remainingText = computed(() => formatWholeDecimal(remaining.value));
const avgSpeedText = computed(() => formatLeafAvgSpeed(uiState.avgSpeedPerMin));
const etaText = computed(() =>
  formatEtaDuration(remaining.value, uiState.etaSeconds, leafQueue.state.collected > 0)
);
const avgSpeedTitle = computed(() => '近 10 分钟滚动窗口平均拾取速度（重启自动保留）');
const etaTitle = computed(() => '按近 10 分钟平均拾取速度估算剩余树叶全部拾完所需时间');

const srelmLabel = computed(() => {
  switch (uiState.srelmStatus) {
    case 'connected':
      return 'Srelm 已连接';
    case 'reconnecting':
      return 'Srelm 重连中';
    default:
      return 'Srelm 连接中';
  }
});

const srelmTitle = computed(() => `Srelm 事件总线状态：${srelmLabel.value}`);

function toggleUpgrade() {
  if (uiState.hudEditMode) return;
  props.engine.togglePanel();
}

onMounted(() => {
  measureContainer();
  window.addEventListener('resize', measureContainer);
  if (typeof ResizeObserver !== 'undefined' && hudLayerRef.value) {
    resizeObserver = new ResizeObserver(measureContainer);
    resizeObserver.observe(hudLayerRef.value);
  }

  registerGoldTargetGetter(() => {
    const el = coinRef.value;
    if (!el) return null;
    const rect = el.getBoundingClientRect();
    if (rect.width === 0 && rect.height === 0) return null;
    return {
      x: rect.left + rect.width / 2,
      y: rect.top + rect.height / 2,
    };
  });

  registerGoldSpotGetter(() => {
    const el = topRightRef.value;
    if (!el) return null;
    const rect = el.getBoundingClientRect();
    if (rect.width === 0 && rect.height === 0) return null;
    return {
      x: rect.left + rect.width / 2,
      y: rect.top + rect.height / 2,
      r: 0,
      w: Math.max(220, rect.width + 32),
      h: Math.max(96, rect.height + 28),
    };
  });
});

onUnmounted(() => {
  window.removeEventListener('resize', measureContainer);
  resizeObserver?.disconnect();
  resizeObserver = null;
  if (pulseTimer !== null) {
    clearTimeout(pulseTimer);
    pulseTimer = null;
  }
  registerGoldTargetGetter(null);
  registerGoldSpotGetter(null);
});
</script>
