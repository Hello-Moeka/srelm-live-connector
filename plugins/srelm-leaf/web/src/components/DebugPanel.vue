<template>
  <div class="debug-panel">
    <button class="toggle" type="button" data-testid="debug-toggle" @click="collapsed = !collapsed">
      {{ collapsed ? '调试面板' : '收起调试' }}
    </button>
    <div v-if="!collapsed" class="content">
      <div class="row">
        <input v-model="giftName" type="text" placeholder="礼物名（可空）" />
      </div>
      <div class="row">
        <button
          v-for="preset in presets"
          :key="preset.label"
          class="gift"
          type="button"
          @click="sendGift(preset.price, giftName)"
        >
          {{ preset.label }}
        </button>
      </div>
      <div class="row">
        <input v-model.number="customPrice" type="number" min="0" step="0.1" placeholder="金额（元）" />
        <button class="gift" type="button" @click="sendGift(customPrice, giftName)">送礼</button>
      </div>
      <div class="row">
        <span class="label">Srelm模拟</span>
        <button class="gift" type="button" @click="sendSuperchat(30)">模拟 SC 30元</button>
        <button class="gift" type="button" @click="sendGuard(3, 198)">模拟舰长</button>
      </div>
      <div class="info">
        自定义掉落 {{ customCount() }} 项 · 队列分段 {{ segmentCount() }}
      </div>
      <div class="row">
        <span class="label">投放特殊叶</span>
        <button
          v-for="item in specialKinds"
          :key="item.kind"
          :class="['gift', item.css]"
          type="button"
          @click="spawnSpecial(item.kind, 30)"
        >
          {{ item.label }}
        </button>
        <button class="gift" type="button" @click="unlockSpecials">点亮叶种</button>
      </div>
      <div class="row">
        <button class="gift" type="button" @click="fillBag">装满袋子</button>
        <button class="gift" type="button" @click="addDebugGold">+1e6 金币</button>
        <button class="gift danger" type="button" @click="clearSave">清空存档</button>
      </div>
      <div class="row">
        <span class="label">新手教程</span>
        <button class="gift" type="button" @click="replayTutorial">重看教程</button>
      </div>
      <div class="info">
        已收集 {{ leafQueue.state.collected }} · 在屏 {{ leafQueue.state.onScreen }} · 排队
        {{ leafQueue.state.pending }} · 金币 {{ fmt(progressState.gold) }} · PP {{ progressState.pp }}
      </div>
      <div class="info" data-testid="debug-fps">
        帧率 {{ fpsText }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue';
import { getCustomDrops, resolveDropPoolForEvent } from '../game/customDrops';
import { Decimal, formatDecimal } from '../game/decimal';
import type { LeafEngine } from '../game/engine';
import {
  clearSaveStorage,
  resetProgressState,
  resetTutorialDoneFlag,
  setSuppressSaveOnUnload,
} from '../game/save';
import { addGold, LeafKind, progressState } from '../game/skills';
import { leafQueue } from '../game/state';

const collapsed = ref(true);
const customPrice = ref(0.1);
const giftName = ref('');
const fpsText = ref('-- FPS');

let fpsRaf = 0;
let fpsFrames = 0;
let fpsLastSample = 0;

function sampleFps(now: number) {
  if (collapsed.value) {
    fpsRaf = 0;
    return;
  }
  if (fpsLastSample === 0) {
    fpsLastSample = now;
    fpsFrames = 0;
  } else {
    fpsFrames++;
    const elapsed = now - fpsLastSample;
    if (elapsed >= 500) {
      const fps = Math.round((fpsFrames * 1000) / elapsed);
      const frameMs = (elapsed / fpsFrames).toFixed(1);
      fpsText.value = `${fps} FPS (${frameMs}ms)`;
      fpsFrames = 0;
      fpsLastSample = now;
    }
  }
  fpsRaf = requestAnimationFrame(sampleFps);
}

watch(collapsed, (isCollapsed) => {
  if (!isCollapsed) {
    fpsLastSample = 0;
    fpsFrames = 0;
    if (!fpsRaf) fpsRaf = requestAnimationFrame(sampleFps);
  } else if (fpsRaf) {
    cancelAnimationFrame(fpsRaf);
    fpsRaf = 0;
  }
});

onMounted(() => {
  if (!collapsed.value && !fpsRaf) {
    fpsRaf = requestAnimationFrame(sampleFps);
  }
});

onUnmounted(() => {
  if (fpsRaf) {
    cancelAnimationFrame(fpsRaf);
    fpsRaf = 0;
  }
});

const specialKinds: Array<{ kind: LeafKind; label: string; css: string }> = [
  { kind: 'gold', label: '金叶', css: 'kind-gold' },
  { kind: 'charged', label: '带电', css: 'kind-charged' },
  { kind: 'bomb', label: '爆炸', css: 'kind-bomb' },
  { kind: 'normal', label: '普通', css: '' },
];

const presets = [
  { label: '0.1元', price: 0.1 },
  { label: '1元', price: 1 },
  { label: '10元', price: 10 },
  { label: '50元', price: 50 },
];

function getEngine(): LeafEngine | undefined {
  return (window as unknown as { __leafEngine?: LeafEngine }).__leafEngine;
}

function sendGift(price: number, name: string) {
  if (!Number.isFinite(price) || price <= 0) return;
  const trimmed = (name ?? '').trim();
  const pool = resolveDropPoolForEvent('gift', trimmed.length > 0 ? trimmed : undefined);
  if (!pool) {
    console.warn('[DebugPanel] 该礼物名既不产内置叶、也无自定义图命中：', trimmed);
    return;
  }
  leafQueue.addGift(price, pool, '调试观众', 'debug-gift');
}

function sendSuperchat(amount: number) {
  const pool = resolveDropPoolForEvent('superchat');
  if (!pool) return;
  leafQueue.addGift(amount, pool, 'SC观众', 'debug-sc');
}

function sendGuard(level: number, price: number) {
  const pool = resolveDropPoolForEvent('guard', undefined, level);
  if (!pool) return;
  leafQueue.addGift(price, pool, '舰长观众', 'debug-guard');
}

function customCount() {
  return getCustomDrops().length;
}

function segmentCount() {
  return leafQueue.pendingSegmentCount;
}

function fillBag() {
  getEngine()?.fillBagForDebug();
}

function spawnSpecial(kind: LeafKind, count = 30) {
  const trimmed = (giftName.value ?? '').trim();
  getEngine()?.spawnKindForDebug(kind, count, trimmed.length > 0 ? trimmed : undefined);
}

function unlockSpecials() {
  progressState.levels.charged = 5;
  progressState.levels.bomb = 5;
  progressState.levels.goldRate = 5;
}

function addDebugGold() {
  addGold(1e6);
}

function replayTutorial() {
  getEngine()?.replayTutorial();
}

async function clearSave() {
  if (window.confirm('确定清空存档并重新开始？当前进度将丢失。')) {
    setSuppressSaveOnUnload(true);
    getEngine()?.clearAllLeaves();
    resetProgressState();
    resetTutorialDoneFlag();
    await clearSaveStorage();
    window.location.reload();
  }
}

function fmt(v: Decimal) {
  return formatDecimal(v);
}
</script>
