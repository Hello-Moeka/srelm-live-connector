<template>
  <div class="hud-layer">
    <!-- Left Vernier Caliper Specimen Progress Card -->
    <div v-if="mode !== 'none'" class="hud-progress-card">
      <div class="hud-progress-head">
        <span class="hud-progress-title">本场标本采录</span>
        <span v-if="mode === 'bar' || mode === 'both'" class="hud-progress-pct">{{ pctText }}</span>
      </div>
      <div v-if="mode === 'bar' || mode === 'both'" class="hud-vernier-track">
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
    </div>

    <!-- Top-Right Specimen Ledger Gold + Srelm Status + Upgrade Button -->
    <div ref="topRightRef" class="hud-top-right">
      <div class="hud-gold-pill">
        <span
          ref="coinRef"
          :class="['hud-coin-emblem', { pulsing: isPulsing }]"
          aria-hidden="true"
        >叶</span>
        <span class="hud-gold-value">{{ goldText }}</span>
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
    <div :class="['hud-intake-pill', { hidden: !uiState.intakeVisible }]">
      {{ uiState.intakeRate.toFixed(1) }} /s
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { formatWholeDecimal } from '../game/decimal';
import type { LeafEngine } from '../game/engine';
import { progressState } from '../game/skills';
import { leafQueue } from '../game/state';
import {
  registerGoldSpotGetter,
  registerGoldTargetGetter,
  uiState,
} from '../game/uiBridge';

const props = defineProps<{
  engine: LeafEngine;
}>();

const coinRef = ref<HTMLElement | null>(null);
const topRightRef = ref<HTMLElement | null>(null);
const isPulsing = ref(false);
let pulseTimer: number | null = null;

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
  props.engine.togglePanel();
}

onMounted(() => {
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
  if (pulseTimer !== null) {
    clearTimeout(pulseTimer);
    pulseTimer = null;
  }
  registerGoldTargetGetter(null);
  registerGoldSpotGetter(null);
});
</script>
