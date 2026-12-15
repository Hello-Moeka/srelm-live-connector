<template>
  <div v-if="tutorialUiState.active" class="tutorial-root">
    <div v-if="spot" class="tutorial-spot" :style="spotStyle">
      <span class="tutorial-ring"></span>
      <span class="tutorial-ring tutorial-ring-late"></span>
    </div>
    <div v-else class="tutorial-dim"></div>
    <div class="tutorial-bar">
      <span class="tutorial-label">{{ tutorialUiState.label }}</span>
      <span class="tutorial-text">{{ tutorialUiState.text }}</span>
      <span class="tutorial-step-no">{{ tutorialUiState.index + 1 }}/{{ tutorialUiState.total }}</span>
      <button class="tutorial-skip" type="button" @click="skip">跳过</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import {
  tutorialControllerRef,
  tutorialSpotRef,
  tutorialUiState,
  TutorialSpot,
} from '../game/tutorial';

const spot = ref<TutorialSpot | null>(null);
let rafId = 0;

const ROUNDED_RADIUS = 28;

const spotStyle = computed(() => {
  const s = spot.value;
  if (!s) return {};
  if (s.w !== undefined && s.h !== undefined) {
    return {
      left: `${s.x}px`,
      top: `${s.y}px`,
      width: `${s.w}px`,
      height: `${s.h}px`,
      borderRadius: `${ROUNDED_RADIUS}px`,
    };
  }
  const size = Math.max(40, s.r * 2);
  return {
    left: `${s.x}px`,
    top: `${s.y}px`,
    width: `${size}px`,
    height: `${size}px`,
    borderRadius: '50%',
  };
});

function poll() {
  if (!tutorialUiState.active) {
    rafId = 0;
    return;
  }
  const next = tutorialSpotRef.current;
  const cur = spot.value;
  if (
    next === null ||
    cur === null ||
    next.x !== cur.x ||
    next.y !== cur.y ||
    next.r !== cur.r ||
    next.w !== cur.w ||
    next.h !== cur.h
  ) {
    spot.value = next;
  }
  rafId = requestAnimationFrame(poll);
}

function skip() {
  tutorialControllerRef.current?.skip();
}

watch(
  () => tutorialUiState.active,
  (active) => {
    if (active) {
      if (!rafId) rafId = requestAnimationFrame(poll);
    } else if (rafId) {
      cancelAnimationFrame(rafId);
      rafId = 0;
      spot.value = null;
    }
  },
  { immediate: true }
);

onUnmounted(() => {
  if (rafId) {
    cancelAnimationFrame(rafId);
    rafId = 0;
  }
});
</script>
