<template>
  <div
    v-if="uiState.endShiftModalOpen"
    class="hb-confirm-overlay"
    @pointerdown="overlayDown = ($event.target === $event.currentTarget)"
    @click.self="onOverlayClick"
  >
    <div class="hb-grid-surface hb-frame hb-tape hb-confirm-dialog" role="dialog" aria-modal="true">
      <div style="display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px;">
        <div>
          <span class="hb-stamp">SHIFT ARCHIVE · 结业归档</span>
          <h2 style="margin: 6px 0 0; font-family: var(--hb-font-serif); font-size: 22px; color: var(--hb-gold-bright);">
            下播结算
          </h2>
        </div>
        <button class="hb-close-btn" type="button" @click="cancel">关闭</button>
      </div>

      <p style="margin: 0 0 14px; font-size: 13px; color: var(--hb-ink-dim); line-height: 1.5;">
        确认下播将清零本场金币、技能等级与未捡树叶，为下次开播重新记录。确定归档本次直播？
      </p>

      <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 10px; margin-bottom: 14px;">
        <div class="hb-card" style="padding: 12px; border-radius: 8px;">
          <div style="font-size: 12px; color: var(--hb-ink-dim);">本场获得金币</div>
          <div style="font-family: var(--hb-font-mono); font-size: 22px; color: var(--hb-gold-bright); margin-top: 4px;">
            {{ formatWholeDecimal(progressState.stats.shiftGold) }}
          </div>
        </div>
        <div class="hb-card" style="padding: 12px; border-radius: 8px;">
          <div style="font-size: 12px; color: var(--hb-ink-dim);">本场收获叶子</div>
          <div style="font-family: var(--hb-font-mono); font-size: 22px; color: var(--hb-ink); margin-top: 4px;">
            {{ formatWholeDecimal(leafQueue.state.shiftCollected) }} 片
          </div>
        </div>
      </div>

      <div class="hb-card" style="padding: 12px 14px; border-radius: 8px; margin-bottom: 18px;">
        <div style="font-size: 12px; color: var(--hb-ink-soft); margin-bottom: 8px;">本场投喂名录 TOP 10</div>
        <div v-if="ranking.length === 0" style="font-size: 12px; color: var(--hb-ink-dim); padding: 8px 0;">
          本场暂无礼物记录
        </div>
        <div v-else style="display: flex; flex-direction: column; gap: 6px; max-height: 180px; overflow-y: auto;">
          <div
            v-for="(item, idx) in ranking"
            :key="`${item.name}-${idx}`"
            style="display: flex; justify-content: space-between; font-size: 13px;"
          >
            <span>{{ idx + 1 }}. {{ item.name }}</span>
            <span style="font-family: var(--hb-font-mono); color: var(--hb-gold-bright);">
              {{ formatWholeDecimal(item.leaves) }} 叶
            </span>
          </div>
        </div>
      </div>

      <div style="display: flex; justify-content: flex-end; gap: 10px;">
        <button class="hb-btn" type="button" @click="cancel">继续直播 (ESC)</button>
        <button class="hb-btn hb-btn-seal" type="button" @click="confirm">确认下播并归档</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { formatWholeDecimal } from '../game/decimal';
import type { LeafEngine } from '../game/engine';
import { progressState } from '../game/skills';
import { leafQueue } from '../game/state';
import { uiState } from '../game/uiBridge';

const props = defineProps<{
  engine: LeafEngine;
}>();

const ranking = computed(() => {
  void leafQueue.audience;
  return leafQueue.computeRanking(10);
});

const overlayDown = ref(false);

function onOverlayClick() {
  if (!overlayDown.value) return;
  overlayDown.value = false;
  cancel();
}

function cancel() {
  uiState.endShiftModalOpen = false;
  props.engine.playUiSfx('menu_close');
}

function confirm() {
  props.engine.playUiSfx('sell');
  props.engine.doEndShift();
}
</script>
