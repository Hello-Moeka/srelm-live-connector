<template>
  <LeafScene />
</template>

<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue';
import { isControlMode, recordUserInteraction } from './bridge/persistence';
import LeafScene from './components/LeafScene.vue';
import { uiState } from './game/uiBridge';

let lastMoveHeartbeat = 0;

function onUserActivity(): void {
  recordUserInteraction();
}

function onControlPointerMove(): void {
  const now = Date.now();
  if (now - lastMoveHeartbeat < 5000) return;
  lastMoveHeartbeat = now;
  recordUserInteraction(now);
}

onMounted(() => {
  const ctrl = isControlMode();
  uiState.controlMode = ctrl;
  window.addEventListener('pointerdown', onUserActivity, { passive: true });
  window.addEventListener('keydown', onUserActivity, { passive: true });
  if (ctrl) {
    recordUserInteraction();
    window.addEventListener('pointermove', onControlPointerMove, { passive: true });
  }
});

onUnmounted(() => {
  window.removeEventListener('pointerdown', onUserActivity);
  window.removeEventListener('keydown', onUserActivity);
  window.removeEventListener('pointermove', onControlPointerMove);
});
</script>
