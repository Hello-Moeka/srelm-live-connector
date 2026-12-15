<template>
  <div
    v-if="uiState.panelOpen"
    class="hb-modal-backdrop"
    @pointerdown="backdropDown = ($event.target === $event.currentTarget)"
    @click.self="onBackdropClick"
  >
    <div class="hb-grid-surface hb-frame hb-panel-shell" role="dialog" aria-modal="true">
      <header class="hb-panel-header">
        <div class="hb-brand">
          <span class="hb-brand-mark">捡叶子模拟器 · 植物标本馆</span>
          <span class="hb-stamp">v1.0</span>
        </div>

        <nav class="hb-tabs" aria-label="图鉴分页">
          <button
            v-for="tab in TABS"
            :key="tab.key"
            type="button"
            :class="['hb-tab-btn', { active: uiState.activeTab === tab.key }]"
            :data-testid="`tab-${tab.key}`"
            @click="switchTab(tab.key)"
          >
            {{ tab.label }}
          </button>
        </nav>

        <div class="hb-header-right">
          <div class="hb-header-gold">
            <span class="hud-coin-emblem" style="width: 18px; height: 18px; font-size: 10px;">叶</span>
            <span>{{ formatWholeDecimal(progressState.gold) }}</span>
          </div>
          <button class="hb-close-btn" type="button" @click="close">关闭 · ESC</button>
        </div>
      </header>

      <div class="hb-panel-body">
        <SkillTreePanel v-if="uiState.activeTab === 'skills'" :engine="engine" />
        <SettingsPanel v-else-if="uiState.activeTab === 'settings'" :engine="engine" />
        <LeaderboardPanel v-else />
      </div>
    </div>

    <EndShiftModal :engine="engine" />
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { formatWholeDecimal } from '../game/decimal';
import type { LeafEngine } from '../game/engine';
import { progressState } from '../game/skills';
import { uiState, UpgradeTabKey } from '../game/uiBridge';
import EndShiftModal from './EndShiftModal.vue';
import LeaderboardPanel from './LeaderboardPanel.vue';
import SettingsPanel from './SettingsPanel.vue';
import SkillTreePanel from './SkillTreePanel.vue';

const props = defineProps<{
  engine: LeafEngine;
}>();

const TABS: Array<{ key: UpgradeTabKey; label: string }> = [
  { key: 'skills', label: '技能图谱' },
  { key: 'settings', label: '馆藏设置' },
  { key: 'leaderboard', label: '贡献榜' },
];

function switchTab(tab: UpgradeTabKey) {
  if (uiState.activeTab === tab) return;
  uiState.activeTab = tab;
  props.engine.playUiSfx('highlight');
}

const backdropDown = ref(false);

function onBackdropClick() {
  if (!backdropDown.value) return;
  backdropDown.value = false;
  close();
}

function close() {
  props.engine.closePanel();
}
</script>
