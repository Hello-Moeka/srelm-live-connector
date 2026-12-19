<template>
  <LeafScene />
</template>

<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue';
import { recordUserInteraction } from './bridge/persistence';
import LeafScene from './components/LeafScene.vue';

function onUserActivity(): void {
  recordUserInteraction();
}

onMounted(() => {
  window.addEventListener('pointerdown', onUserActivity, { passive: true });
  window.addEventListener('keydown', onUserActivity, { passive: true });
});

onUnmounted(() => {
  window.removeEventListener('pointerdown', onUserActivity);
  window.removeEventListener('keydown', onUserActivity);
});
</script>
