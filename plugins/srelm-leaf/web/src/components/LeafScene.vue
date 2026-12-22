<template>
  <div
    ref="containerRef"
    :class="[
      'leaf-scene',
      uiState.controlMode ? 'leaf-control-mode' : '',
      uiState.controlMode ? (uiState.controlBgStyle === 'checker' ? 'leaf-bg-checker' : 'leaf-bg-dark') : '',
    ]"
  >
    <GameHud :engine="engine" />
    <UpgradePanel :engine="engine" />
    <DebugPanel v-if="isDebug" />
    <TutorialOverlay />

    <div
      v-if="uiState.controlMode && !uiState.hudEditMode"
      :class="['control-mode-bar', { collapsed: controlBarCollapsed }]"
      data-testid="control-mode-bar"
      @pointerdown.stop
    >
      <template v-if="!controlBarCollapsed">
        <span class="control-mode-tag">主播操控页 · 同步 OBS / 直播姬</span>
        <button
          type="button"
          :class="['control-mode-btn', { active: uiState.hudEditMode }]"
          @click="toggleHudEdit"
        >
          {{ uiState.hudEditMode ? '完成 HUD 调整' : '调整 HUD' }}
        </button>
        <button type="button" class="control-mode-btn" @click="toggleControlBg">
          {{ uiState.controlBgStyle === 'checker' ? '切换深色底' : '切换透明格' }}
        </button>
        <button
          type="button"
          :class="['control-mode-btn', { active: uiState.localMuted }]"
          @click="toggleLocalMute"
        >
          {{ uiState.localMuted ? '恢复声音' : '本页静音' }}
        </button>
      </template>
      <button
        type="button"
        class="control-mode-btn control-mode-collapse"
        :title="controlBarCollapsed ? '展开操控栏' : '收起操控栏'"
        @click="controlBarCollapsed = !controlBarCollapsed"
      >
        {{ controlBarCollapsed ? '操控栏' : '收起' }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue';
import { connectSrelmEvents } from '../bridge/srelmClient';
import { LeafEngine } from '../game/engine';
import { isTutorialDone } from '../game/save';
import { TutorialController } from '../game/tutorial';
import { uiState } from '../game/uiBridge';
import DebugPanel from './DebugPanel.vue';
import GameHud from './GameHud.vue';
import TutorialOverlay from './TutorialOverlay.vue';
import UpgradePanel from './UpgradePanel.vue';

import BirchA from '../assets/leaves/Birch_A.png';
import BirchB from '../assets/leaves/Birch_B.png';
import HazelA from '../assets/leaves/Hazel_A.png';
import HazelB from '../assets/leaves/Hazel_B.png';
import Lombardy from '../assets/leaves/Lombardy.png';
import LondonPlaneA from '../assets/leaves/London_Plane_A.png';
import LondonPlaneB from '../assets/leaves/London_Plane_B.png';
import Maple from '../assets/leaves/Maple.png';
import SessileOakA from '../assets/leaves/Sessile_Oak_A.png';
import SessileOakB from '../assets/leaves/Sessile_Oak_B.png';
import SweetChestnutA from '../assets/leaves/Sweet_Chestnut_A.png';
import SweetChestnutB from '../assets/leaves/Sweet_Chestnut_B.png';
import Sycamore from '../assets/leaves/Sycamore.png';
import TulipPoplar from '../assets/leaves/Tulip_Poplar.png';
import WillowA from '../assets/leaves/Willow_A.png';
import WillowB from '../assets/leaves/Willow_B.png';
import WychElm from '../assets/leaves/Wych_Elm.png';

import Flower1 from '../assets/sounds/leaves/Flower_1.mp3';
import Flower2 from '../assets/sounds/leaves/Flower_2.mp3';
import Flower3 from '../assets/sounds/leaves/Flower_3.mp3';
import Flower4 from '../assets/sounds/leaves/Flower_4.mp3';
import Flower5 from '../assets/sounds/leaves/Flower_5.mp3';
import Flower6 from '../assets/sounds/leaves/Flower_6.mp3';
import Flower7 from '../assets/sounds/leaves/Flower_7.mp3';
import Flower8 from '../assets/sounds/leaves/Flower_8.mp3';
import Flower9 from '../assets/sounds/leaves/Flower_9.mp3';
import Flower10 from '../assets/sounds/leaves/Flower_10.mp3';

import CurrencySfx from '../assets/sounds/ui/Currency.mp3';
import DialogueBlipSfx from '../assets/sounds/ui/Dialogue_Blip.mp3';
import DialogueExpressionSfx from '../assets/sounds/ui/Dialogue_Expression.mp3';
import ElectricSfx from '../assets/sounds/ui/Electric.mp3';
import ExplosionSfx from '../assets/sounds/ui/Explosion.mp3';
import HighlightSfx from '../assets/sounds/ui/Highlight.mp3';
import LockSfx from '../assets/sounds/ui/Lock.mp3';
import MenuCloseSfx from '../assets/sounds/ui/Menu_Close.mp3';
import MenuOpenSfx from '../assets/sounds/ui/Menu_Open.mp3';
import PurchaseSfx from '../assets/sounds/ui/Purchase.mp3';
import SellSfx from '../assets/sounds/ui/Sell.mp3';
import UnlockSfx from '../assets/sounds/ui/Unlock.mp3';
import WarningSfx from '../assets/sounds/ui/Warning.mp3';

import LeafBagSheet from '../assets/ui/leaf_bag.png';
import MouseRightIcon from '../assets/ui/mouse_right.png';
import ArrowUpFilled from '../assets/ui/arrow_up_filled.png';
import ArrowUpOutline from '../assets/ui/arrow_up_outline.png';
import ArrowDownFilled from '../assets/ui/arrow_down_filled.png';
import ArrowDownOutline from '../assets/ui/arrow_down_outline.png';
import ArrowLeftFilled from '../assets/ui/arrow_left_filled.png';
import ArrowLeftOutline from '../assets/ui/arrow_left_outline.png';
import ArrowRightFilled from '../assets/ui/arrow_right_filled.png';
import ArrowRightOutline from '../assets/ui/arrow_right_outline.png';

const containerRef = ref<HTMLElement | null>(null);
const controlBarCollapsed = ref(false);
const params = new URLSearchParams(window.location.search);
const isDebug = params.has('debug');
const tutorialOff = params.get('tutorial') === 'off';

function toggleHudEdit() {
  if (uiState.hudEditMode) {
    engine.exitHudEditMode();
  } else {
    engine.enterHudEditMode();
  }
}

function toggleControlBg() {
  uiState.controlBgStyle = uiState.controlBgStyle === 'checker' ? 'dark' : 'checker';
}

function toggleLocalMute() {
  engine.setLocalMuted(!uiState.localMuted);
}

const leafImages = [
  BirchA,
  BirchB,
  HazelA,
  HazelB,
  Lombardy,
  LondonPlaneA,
  LondonPlaneB,
  Maple,
  SessileOakA,
  SessileOakB,
  SweetChestnutA,
  SweetChestnutB,
  Sycamore,
  TulipPoplar,
  WillowA,
  WillowB,
  WychElm,
];

const leafSounds = [
  Flower1,
  Flower2,
  Flower3,
  Flower4,
  Flower5,
  Flower6,
  Flower7,
  Flower8,
  Flower9,
  Flower10,
];

const uiSounds: Record<string, string> = {
  currency: CurrencySfx,
  dialogue_blip: DialogueBlipSfx,
  dialogue_expression: DialogueExpressionSfx,
  electric: ElectricSfx,
  explosion: ExplosionSfx,
  highlight: HighlightSfx,
  lock: LockSfx,
  menu_close: MenuCloseSfx,
  menu_open: MenuOpenSfx,
  purchase: PurchaseSfx,
  sell: SellSfx,
  unlock: UnlockSfx,
  warning: WarningSfx,
};

const dirIcons = {
  up: { filled: ArrowUpFilled, outline: ArrowUpOutline },
  down: { filled: ArrowDownFilled, outline: ArrowDownOutline },
  left: { filled: ArrowLeftFilled, outline: ArrowLeftOutline },
  right: { filled: ArrowRightFilled, outline: ArrowRightOutline },
};

const engine = new LeafEngine();
if (isDebug) {
  (window as unknown as { __leafEngine?: LeafEngine }).__leafEngine = engine;
}

let stopSse: (() => void) | null = null;

onMounted(async () => {
  const el = containerRef.value;
  if (!el) return;
  await engine.mount(
    el,
    leafImages,
    leafSounds,
    LeafBagSheet,
    MouseRightIcon,
    dirIcons,
    uiSounds
  );
  if (isDebug) {
    (window as unknown as { __leafEngine?: LeafEngine }).__leafEngine = engine;
  }
  stopSse = connectSrelmEvents();
  if (!tutorialOff && !isTutorialDone()) {
    const tut = new TutorialController(engine);
    engine.attachTutorial(tut);
    tut.start();
  }
});

onUnmounted(() => {
  stopSse?.();
  stopSse = null;
  engine.dispose();
});
</script>
