<template>
  <div class="hb-scroll-pane">
    <div class="hb-settings-grid">
      <!-- Shift Summary Cards -->
      <div style="display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 14px;">
        <div class="hb-card hb-tape" style="padding: 16px 18px; border-radius: 10px;">
          <div style="font-size: 12px; color: var(--hb-ink-dim); margin-bottom: 6px;">本场收获叶子</div>
          <div style="font-family: var(--hb-font-mono); font-size: 28px; color: var(--hb-ink);">
            {{ shiftLeavesText }} <span style="font-size: 14px; color: var(--hb-ink-dim);">片</span>
          </div>
        </div>
        <div class="hb-card hb-tape" style="padding: 16px 18px; border-radius: 10px;">
          <div style="font-size: 12px; color: var(--hb-ink-dim); margin-bottom: 6px;">本场累计金币</div>
          <div style="font-family: var(--hb-font-mono); font-size: 28px; color: var(--hb-gold-bright);">
            {{ shiftGoldText }}
          </div>
        </div>
      </div>

      <!-- Audience Top 10 Ledger -->
      <section class="hb-card hb-section-card">
        <div style="display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px;">
          <h3 class="hb-section-title" style="margin: 0;">观众投喂榜 · TOP 10</h3>
          <span class="hb-stamp">馆藏贡献名录</span>
        </div>

        <div
          v-if="ranking.length === 0"
          style="padding: 36px 16px; text-align: center; color: var(--hb-ink-dim); font-size: 14px; border: 1px dashed var(--hb-border-soft); border-radius: 8px;"
        >
          本场尚无观众礼物记录，开播收到投喂后将自动按叶片数量排序。
        </div>

        <div v-else style="display: flex; flex-direction: column; gap: 8px;">
          <div
            v-for="(entry, idx) in ranking"
            :key="`${entry.name}-${idx}`"
            style="display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 10px 14px; border-radius: 8px; background: rgba(12, 17, 13, 0.72); border: 1px solid var(--hb-border-soft);"
          >
            <div style="display: flex; align-items: center; gap: 12px; min-width: 0;">
              <span
                style="width: 28px; height: 28px; border-radius: 50%; display: inline-flex; align-items: center; justify-content: center; font-family: var(--hb-font-mono); font-size: 13px; flex: none;"
                :style="rankBadgeStyle(idx)"
              >
                {{ idx + 1 }}
              </span>
              <span style="font-size: 15px; color: var(--hb-ink); overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">
                {{ entry.name }}
              </span>
            </div>
            <span style="font-family: var(--hb-font-mono); font-size: 15px; color: var(--hb-gold-bright); flex: none;">
              {{ formatWholeDecimal(entry.leaves) }} 叶
            </span>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { formatWholeDecimal } from '../game/decimal';
import { progressState } from '../game/skills';
import { leafQueue } from '../game/state';

const shiftLeavesText = computed(() => formatWholeDecimal(leafQueue.state.shiftCollected));
const shiftGoldText = computed(() => formatWholeDecimal(progressState.stats.shiftGold));
const ranking = computed(() => {
  void leafQueue.audience;
  void leafQueue.state.shiftLeaves;
  return leafQueue.computeRanking(10);
});

function rankBadgeStyle(idx: number) {
  if (idx === 0) {
    return { background: 'rgba(244, 208, 120, 0.22)', border: '1px solid #f4d078', color: '#f4d078' };
  }
  if (idx === 1) {
    return { background: 'rgba(205, 214, 204, 0.18)', border: '1px solid #c8d2c6', color: '#e2eae0' };
  }
  if (idx === 2) {
    return { background: 'rgba(212, 123, 90, 0.2)', border: '1px solid #d47b5a', color: '#efb196' };
  }
  return { background: 'rgba(255, 255, 255, 0.05)', border: '1px solid rgba(176, 198, 156, 0.2)', color: 'var(--hb-ink-dim)' };
}
</script>
