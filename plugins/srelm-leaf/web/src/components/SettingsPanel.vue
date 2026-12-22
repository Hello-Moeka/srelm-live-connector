<template>
  <div class="hb-scroll-pane">
    <div style="display: flex; justify-content: flex-end; align-items: center; margin-bottom: 10px;">
      <button
        v-if="syncPhase === 'error'"
        type="button"
        class="hb-stamp"
        style="cursor: pointer; border-color: #d9534f; color: #ff8e88;"
        @click="retrySync"
      >
        ⚠ 同步失败，点击重试
      </button>
      <span v-else-if="syncPhase === 'saving'" class="hb-stamp" style="color: var(--hb-gold-bright);">
        ⟳ 正在自动保存…
      </span>
      <span v-else class="hb-stamp" style="opacity: 0.9;">
        ✓ 设置已自动保存
      </span>
    </div>
    <div class="hb-settings-grid">
      <!-- 1. Gift Trigger Whitelist (Native Chinese IME + Tag Chips) -->
      <section class="hb-card hb-tape hb-section-card">
        <div style="display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap;">
          <h3 class="hb-section-title">礼物触发白名单</h3>
          <span class="hb-stamp">{{ filterPreview }}</span>
        </div>
        <p class="hb-section-desc">
          设置哪些<strong>付费礼物</strong>会掉出游戏自带树叶（免费礼物不会掉叶，防止刷屏卡顿）。填礼物名、<code>SC</code> 或 <code>舰长</code>；留空或填 <code>*</code> 表示所有付费礼物都掉。
        </p>
        <p
          v-if="uiState.customDropMode === 'customOnly'"
          class="hb-section-desc"
          style="color: var(--hb-gold-bright); margin-top: -6px;"
          data-testid="whitelist-disabled-hint"
        >
          当前已设为「完全关闭内置叶」，上方白名单暂不生效。
        </p>

        <div class="hb-tag-list">
          <span v-if="tags.length === 0" class="hb-tag-chip" style="border-style: dashed; color: var(--hb-gold-bright);">
            *（所有礼物与大航海）
          </span>
          <span v-for="(tag, idx) in tags" :key="`${tag}-${idx}`" class="hb-tag-chip">
            <span>{{ tag }}</span>
            <button
              class="hb-tag-remove"
              type="button"
              :aria-label="`移除 ${tag}`"
              @click="removeTag(idx)"
            >×</button>
          </span>
        </div>

        <div style="display: flex; gap: 8px; align-items: center; flex-wrap: wrap;">
          <input
            v-model="newTagInput"
            class="hb-input"
            style="flex: 1; min-width: 200px;"
            type="text"
            placeholder="输入礼物名称（如：小花花, SC, 舰长），按回车添加…"
            data-testid="whitelist-input"
            @keydown.enter="onEnterAddTag"
          />
          <button class="hb-btn hb-btn-brass" type="button" @click="addTagsFromInput">添加</button>
          <button class="hb-btn" type="button" @click="resetWhitelist">恢复全部 (*)</button>
        </div>
        <p
          v-if="newTagInput.trim().length > 0"
          class="hb-section-desc"
          style="color: var(--hb-gold-bright); margin-top: 4px;"
          data-testid="whitelist-pending-hint"
        >
          有未添加的礼物名「{{ newTagInput.trim() }}」，请按回车或点击「添加」使其生效。
        </p>
      </section>

      <!-- 2. HUD Layout & Font Scale -->
      <section class="hb-card hb-section-card">
        <h3 class="hb-section-title">HUD 布局与字体设置</h3>
        <p class="hb-section-desc">控制采录进度栏显示方式、HUD 整体字体缩放以及各信息卡片的屏幕位置（实时同步至 OBS）。</p>
        <div style="display: flex; flex-direction: column; gap: 16px;">
          <div>
            <div style="font-size: 13px; color: var(--hb-ink-soft); margin-bottom: 8px;">采录进度栏显示</div>
            <div class="hb-segmented">
              <button
                v-for="item in PROGRESS_MODE_ITEMS"
                :key="item.mode"
                type="button"
                :class="['hb-seg-btn', { active: uiState.progressBarMode === item.mode }]"
                @click="selectProgressMode(item.mode)"
              >
                {{ item.label }}
              </button>
            </div>
          </div>

          <div style="display: flex; align-items: center; gap: 12px; flex-wrap: wrap;">
            <span style="font-size: 13px; color: var(--hb-ink-soft); min-width: 84px;">HUD 字体大小</span>
            <input
              :value="uiState.hudFontScale"
              type="range"
              :min="MIN_HUD_FONT_SCALE"
              :max="MAX_HUD_FONT_SCALE"
              step="5"
              style="flex: 1; min-width: 160px; accent-color: var(--hb-gold);"
              data-testid="hud-font-scale-slider"
              @input="onHudFontScaleInput"
            />
            <span style="font-family: var(--hb-font-mono); font-size: 14px; color: var(--hb-gold-bright); min-width: 48px; text-align: right;">
              {{ uiState.hudFontScale }}%
            </span>
            <div style="display: inline-flex; gap: 6px; flex-wrap: wrap;">
              <button
                v-for="preset in HUD_FONT_PRESETS"
                :key="preset"
                type="button"
                :class="['hb-btn', { 'hb-btn-brass': uiState.hudFontScale === preset }]"
                style="padding: 4px 9px; font-size: 12px;"
                @click="selectHudFontScale(preset)"
              >
                {{ preset }}%
              </button>
            </div>
          </div>

          <div style="display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap;">
            <div style="font-size: 12px; color: var(--hb-ink-dim); line-height: 1.5;">
              点击「拖拽调整 HUD 位置」即可自由摆放进度栏、金币栏与拾取速率卡片；平时也可直接按住卡片上的 <code>⋮⋮</code> 把手拖动。
            </div>
            <div style="display: inline-flex; gap: 8px; flex-wrap: wrap;">
              <button
                type="button"
                class="hb-btn hb-btn-brass"
                data-testid="enter-hud-edit-btn"
                @click="enterHudEdit"
              >
                拖拽调整 HUD 位置
              </button>
              <button
                type="button"
                :class="['hb-btn', uiState.hudLocked ? 'hb-btn-brass' : '']"
                data-testid="hud-lock-toggle"
                @click="toggleHudLock"
              >
                {{ uiState.hudLocked ? '位置已锁定' : '锁定 HUD 位置' }}
              </button>
              <button
                type="button"
                class="hb-btn"
                data-testid="reset-hud-pos-btn"
                @click="resetHudPositions"
              >
                重置 HUD 位置
              </button>
            </div>
          </div>
        </div>
      </section>

      <!-- 3. Audio & Visual Effects Preferences -->
      <section class="hb-card hb-section-card">
        <h3 class="hb-section-title">声音与画面流畅度</h3>
        <p class="hb-section-desc">调节游戏音量；如果觉得电脑有点卡，把下面的酷炫光影关掉就行。</p>
        <div style="display: flex; flex-direction: column; gap: 14px;">
          <div style="display: flex; align-items: center; gap: 12px; flex-wrap: wrap;">
            <span style="font-size: 13px; color: var(--hb-ink-soft); min-width: 72px;">主音量</span>
            <input
              v-model.number="volumePercent"
              type="range"
              min="0"
              max="100"
              step="1"
              style="flex: 1; min-width: 160px; accent-color: var(--hb-gold);"
              data-testid="volume-slider"
              @input="onVolumeInput"
            />
            <span style="font-family: var(--hb-font-mono); font-size: 14px; color: var(--hb-gold-bright); min-width: 44px; text-align: right;">
              {{ volumePercent }}%
            </span>
            <button class="hb-btn" type="button" @click="toggleMute">
              {{ volumePercent === 0 ? '恢复音量' : '静音' }}
            </button>
          </div>

          <div style="display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap;">
            <div>
              <div style="font-size: 14px; color: var(--hb-ink);">酷炫光影特效（金叶 / 带电 / 爆炸闪光）</div>
              <div style="font-size: 12px; color: var(--hb-ink-dim);">电脑有点卡的时候关掉它，画面会更流畅。</div>
            </div>
            <button
              type="button"
              :class="['hb-btn', uiState.shadersEnabled ? 'hb-btn-brass' : '']"
              data-testid="shader-toggle-btn"
              @click="toggleShaders"
            >
              {{ uiState.shadersEnabled ? '已开启' : '已关闭' }}
            </button>
          </div>
        </div>
      </section>

      <!-- 4. Custom Gift Drop Plates (IndexedDB) -->
      <section class="hb-card hb-section-card">
        <div style="display: flex; align-items: center; justify-content: space-between; gap: 8px;">
          <h3 class="hb-section-title">自定义礼物掉落图鉴</h3>
          <span style="font-family: var(--hb-font-mono); font-size: 12px; color: var(--hb-ink-dim);">
            共 {{ drops.length }} 张标本图
          </span>
        </div>
        <p class="hb-section-desc">
          上传自定义 PNG/GIF/WebP 图标作为礼物触发掉落叶。支持多张图片拖拽上传，并可按礼物名单独指定触发条件（<code>*</code> 代表全部礼物）。
        </p>

        <div style="margin-bottom: 12px;">
          <div style="font-size: 13px; color: var(--hb-ink-soft); margin-bottom: 8px;">与内置树叶的掉落关系</div>
          <div class="hb-segmented">
            <button
              v-for="item in CUSTOM_DROP_MODE_ITEMS"
              :key="item.mode"
              type="button"
              :class="['hb-seg-btn', { active: uiState.customDropMode === item.mode }]"
              :data-testid="`custom-drop-mode-${item.mode}`"
              @click="selectCustomDropMode(item.mode)"
            >
              {{ item.label }}
            </button>
          </div>
          <div style="font-size: 12px; color: var(--hb-ink-dim); margin-top: 6px;">
            {{ currentCustomDropModeDesc }}
          </div>
        </div>

        <div
          :class="['hb-dropzone', { over: dragOver }]"
          @click="triggerFilePicker"
          @dragover.prevent="dragOver = true"
          @dragleave.prevent="dragOver = false"
          @drop.prevent="onFileDrop"
        >
          <input
            ref="fileInputRef"
            type="file"
            accept="image/*"
            multiple
            style="display: none;"
            @click.stop
            @change="onFilePicked"
          />
          <div style="font-size: 14px; color: var(--hb-gold-bright); font-weight: 500;">
            点击选择图片，或将标本图标拖拽到此处
          </div>
          <div style="font-size: 12px; color: var(--hb-ink-dim); margin-top: 4px;">
            {{ uploadStatus || '图片保存在插件数据目录与本地缓存，换端口或切 OBS 不丢失' }}
          </div>
        </div>

        <div v-if="drops.length > 0" style="display: flex; flex-direction: column; gap: 8px; margin-top: 12px;">
          <div v-for="drop in drops" :key="drop.id" class="hb-drop-row">
            <div class="hb-drop-thumb">
              <img v-if="thumbUrls[drop.id]" :src="thumbUrls[drop.id]" :alt="drop.label" />
              <span v-else style="font-size: 11px; color: var(--hb-ink-dim);">图</span>
            </div>
            <div style="min-width: 110px; max-width: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px;">
              {{ drop.label }}
            </div>
            <input
              :value="drop.triggersRaw"
              class="hb-input"
              style="flex: 1; min-width: 140px;"
              type="text"
              placeholder="触发礼物名（逗号分隔，* 全部）"
              @input="onDropTriggersInput(drop.id, ($event.target as HTMLInputElement).value)"
            />
            <button class="hb-btn hb-btn-seal" type="button" @click="deleteDrop(drop.id)">移除</button>
          </div>
        </div>
      </section>

      <!-- 5. Replay Tutorial -->
      <section class="hb-card hb-section-card" style="display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap;">
        <div>
          <h3 class="hb-section-title" style="margin-bottom: 2px;">采录手册导览</h3>
          <div style="font-size: 12px; color: var(--hb-ink-dim);">重新演示 9 步拾叶与抛袋基础教程。</div>
        </div>
        <button class="hb-btn" type="button" @click="replayTutorial">重看新手教程</button>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import {
  flushStateSync,
  onSyncPhaseChange,
  retryStateSync,
  type StateSyncPhase,
} from '../bridge/persistence';
import {
  addCustomDrop,
  CustomDropItem,
  generateDropId,
  getCustomDrops,
  removeCustomDrop,
  updateCustomDropTriggers,
} from '../game/customDrops';
import {
  deleteDropImage,
  loadAllDropImages,
  putDropImage,
  syncDropTextures,
} from '../game/dropDb';
import type { LeafEngine } from '../game/engine';
import {
  CustomDropMode,
  getGiftFilterPreview,
  getGiftFilterRaw,
  getHudLayout,
  MAX_HUD_FONT_SCALE,
  MIN_HUD_FONT_SCALE,
  normalizeHudFontScale,
  ProgressBarMode,
  resetHudLayout,
  setCustomDropMode,
  setGiftFilterRaw,
  setHudFontScale,
  setHudLocked,
  setProgressBarMode,
  WILDCARD_TOKEN,
} from '../game/settings';
import { uiState } from '../game/uiBridge';

const props = defineProps<{
  engine: LeafEngine;
}>();

const PROGRESS_MODE_ITEMS: Array<{ mode: ProgressBarMode; label: string }> = [
  { mode: 'none', label: '不显示' },
  { mode: 'bar', label: '仅进度' },
  { mode: 'count', label: '仅数量' },
  { mode: 'both', label: '进度与数量' },
];

const HUD_FONT_PRESETS = [85, 100, 125, 150];

const CUSTOM_DROP_MODE_ITEMS: Array<{ mode: CustomDropMode; label: string; desc: string }> = [
  {
    mode: 'replace',
    label: '命中时替换内置叶',
    desc: '礼物命中自定义贴图时 100% 掉落该贴图，未命中时按上方白名单掉内置树叶。',
  },
  {
    mode: 'mix',
    label: '与内置树叶混掉',
    desc: '命中时自定义贴图与内置树叶同池混合随机掉落。',
  },
  {
    mode: 'customOnly',
    label: '完全关闭内置叶',
    desc: '仅掉落命中的自定义贴图，内置树叶完全关闭。',
  },
];

const currentCustomDropModeDesc = computed(
  () =>
    CUSTOM_DROP_MODE_ITEMS.find((item) => item.mode === uiState.customDropMode)?.desc ??
    CUSTOM_DROP_MODE_ITEMS[0].desc
);

const tags = ref<string[]>([]);
const newTagInput = ref('');
const filterPreview = ref(getGiftFilterPreview());
const syncPhase = ref<StateSyncPhase>('idle');
let stopSyncWatch: (() => void) | null = null;

function retrySync() {
  retryStateSync();
}

function syncTagsFromStorage() {
  const raw = getGiftFilterRaw()
    .split(/[,，]/)
    .map((s) => s.trim())
    .filter((s) => s.length > 0 && s !== WILDCARD_TOKEN);
  tags.value = raw;
  filterPreview.value = getGiftFilterPreview();
}

function commitTags(next: string[]) {
  tags.value = next;
  setGiftFilterRaw(next.length === 0 ? WILDCARD_TOKEN : next.join(', '));
  filterPreview.value = getGiftFilterPreview();
}

function addTagsFromInput() {
  const parts = newTagInput.value
    .split(/[,，]/)
    .map((s) => s.trim())
    .filter((s) => s.length > 0 && s !== WILDCARD_TOKEN);
  if (parts.length === 0) return;
  const merged = [...tags.value];
  for (const part of parts) {
    if (!merged.some((t) => t.toLowerCase() === part.toLowerCase())) {
      merged.push(part);
    }
  }
  newTagInput.value = '';
  commitTags(merged);
  props.engine.playUiSfx('highlight');
}

function onEnterAddTag(e: KeyboardEvent) {
  if (e.isComposing) return;
  addTagsFromInput();
}

function removeTag(index: number) {
  const next = tags.value.filter((_, idx) => idx !== index);
  commitTags(next);
  props.engine.playUiSfx('dialogue_blip');
}

function resetWhitelist() {
  newTagInput.value = '';
  commitTags([]);
  props.engine.playUiSfx('dialogue_blip');
}

function selectProgressMode(mode: ProgressBarMode) {
  setProgressBarMode(mode);
  uiState.progressBarMode = mode;
  props.engine.playUiSfx('highlight');
}

function selectHudFontScale(preset: number) {
  const next = normalizeHudFontScale(preset);
  setHudFontScale(next);
  uiState.hudFontScale = next;
  props.engine.playUiSfx('highlight');
}

function onHudFontScaleInput(e: Event) {
  const next = normalizeHudFontScale(Number((e.target as HTMLInputElement).value));
  setHudFontScale(next);
  uiState.hudFontScale = next;
}

function enterHudEdit() {
  props.engine.enterHudEditMode();
  props.engine.playUiSfx('highlight');
}

function toggleHudLock() {
  const next = !uiState.hudLocked;
  setHudLocked(next);
  uiState.hudLocked = next;
  if (next && uiState.hudEditMode) {
    props.engine.exitHudEditMode();
  }
  props.engine.playUiSfx('highlight');
}

function resetHudPositions() {
  resetHudLayout();
  uiState.hudLayout = getHudLayout();
  props.engine.playUiSfx('dialogue_blip');
}

function selectCustomDropMode(mode: CustomDropMode) {
  setCustomDropMode(mode);
  uiState.customDropMode = mode;
  props.engine.playUiSfx('highlight');
}

const volumePercent = computed({
  get: () => uiState.masterVolume,
  set: (v: number) => props.engine.setMasterVolume(v),
});
let lastNonZeroVolume = 60;

function onVolumeInput() {
  if (volumePercent.value > 0) lastNonZeroVolume = volumePercent.value;
}

function toggleMute() {
  if (uiState.masterVolume > 0) {
    lastNonZeroVolume = uiState.masterVolume;
    props.engine.setMasterVolume(0);
  } else {
    props.engine.setMasterVolume(lastNonZeroVolume || 60);
  }
}

function toggleShaders() {
  props.engine.setShadersEnabled(!uiState.shadersEnabled);
  props.engine.playUiSfx('highlight');
}

// Custom Drops
const fileInputRef = ref<HTMLInputElement | null>(null);
const dragOver = ref(false);
const uploadStatus = ref('');
const drops = ref<CustomDropItem[]>([]);
const thumbUrls = ref<Record<string, string>>({});

let panelDisposed = false;
let thumbRefreshSeq = 0;

function revokeAllThumbs() {
  for (const url of Object.values(thumbUrls.value)) {
    URL.revokeObjectURL(url);
  }
  thumbUrls.value = {};
}

async function refreshDropsAndThumbs() {
  const seq = ++thumbRefreshSeq;
  const snapshotDrops = [...getCustomDrops()];
  drops.value = snapshotDrops;
  const blobs = await loadAllDropImages();
  if (panelDisposed || seq !== thumbRefreshSeq) {
    return;
  }
  revokeAllThumbs();
  const next: Record<string, string> = {};
  for (const d of snapshotDrops) {
    const blob = blobs.get(d.id);
    if (blob) next[d.id] = URL.createObjectURL(blob);
  }
  if (panelDisposed || seq !== thumbRefreshSeq) {
    for (const url of Object.values(next)) {
      URL.revokeObjectURL(url);
    }
    return;
  }
  thumbUrls.value = next;
}

function triggerFilePicker() {
  fileInputRef.value?.click();
  props.engine.playUiSfx('highlight');
}

const MAX_DROP_BYTES = 5 * 1024 * 1024;
const MAX_DROPS_COUNT = 64;
const SUPPORTED_IMAGE_EXT = /\.(png|jpe?g|gif|webp|bmp|avif)$/i;

async function handleFiles(files: FileList | null) {
  if (!files || files.length === 0) return;
  let added = 0;
  let lastError = '';
  for (const file of Array.from(files)) {
    if (file.type === 'image/svg+xml' || /\.svg$/i.test(file.name)) {
      lastError = '不支持 SVG 图片格式，请上传 PNG/JPG/WebP/GIF';
      continue;
    }
    const isImage =
      file.type.startsWith('image/') ||
      (file.type === '' && SUPPORTED_IMAGE_EXT.test(file.name));
    if (!isImage) {
      lastError = `不支持的文件格式：${file.name}（请上传 PNG/JPG/WebP/GIF）`;
      continue;
    }
    if (file.size > MAX_DROP_BYTES) {
      lastError = `图片 ${file.name} 太大啦，请选小于 5MB 的图片`;
      continue;
    }
    if (getCustomDrops().length >= MAX_DROPS_COUNT) {
      lastError = `自定义掉落图最多保存 ${MAX_DROPS_COUNT} 张`;
      break;
    }
    const id = generateDropId();
    try {
      await putDropImage(id, file);
      addCustomDrop({
        id,
        label: file.name.replace(/\.[^.]+$/, '') || '未命名',
        triggersRaw: '*',
      });
      added++;
    } catch (err) {
      lastError = err instanceof Error ? err.message : '导入图片失败';
    }
  }
  if (added > 0) {
    await flushStateSync(false);
    await syncDropTextures();
    await refreshDropsAndThumbs();
    uploadStatus.value = lastError
      ? `已导入 ${added} 张（部分跳过：${lastError}）`
      : `成功导入 ${added} 张掉落图标`;
    props.engine.playUiSfx('unlock');
  } else if (lastError) {
    uploadStatus.value = lastError;
    props.engine.playUiSfx('warning');
  }
}

function onFilePicked(e: Event) {
  const input = e.target as HTMLInputElement;
  void handleFiles(input.files).finally(() => {
    input.value = '';
  });
}

function onFileDrop(e: DragEvent) {
  dragOver.value = false;
  void handleFiles(e.dataTransfer?.files ?? null);
}

function onDropTriggersInput(id: string, value: string) {
  updateCustomDropTriggers(id, value);
  drops.value = [...getCustomDrops()];
}

async function deleteDrop(id: string) {
  try {
    await deleteDropImage(id);
    removeCustomDrop(id);
    await flushStateSync(false);
    await syncDropTextures();
    await refreshDropsAndThumbs();
    props.engine.playUiSfx('sell');
  } catch (err) {
    console.warn('[SettingsPanel] 删除掉落图失败:', err);
  }
}

function replayTutorial() {
  props.engine.replayTutorial();
}

watch(
  () => uiState.settingsSyncSeq,
  () => {
    syncTagsFromStorage();
  }
);

watch(
  () => uiState.customDropsSyncSeq,
  () => {
    void refreshDropsAndThumbs();
  }
);

onMounted(() => {
  stopSyncWatch = onSyncPhaseChange((phase) => {
    syncPhase.value = phase;
  });
  syncTagsFromStorage();
  if (uiState.masterVolume > 0) lastNonZeroVolume = uiState.masterVolume;
  void refreshDropsAndThumbs();
});

onUnmounted(() => {
  stopSyncWatch?.();
  stopSyncWatch = null;
  panelDisposed = true;
  thumbRefreshSeq++;
  revokeAllThumbs();
});
</script>
