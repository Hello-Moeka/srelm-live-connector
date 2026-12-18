import { createApp } from 'vue';
import App from './App.vue';
import './style.css';
import './styles/herbarium.css';
import { applyRemoteSyncState, hydrateFromBackend } from './bridge/hydrate';
import { flushStateSync, hasPendingStateSync, setStateSyncListener } from './bridge/persistence';
import { loadCustomDropsFromStorage } from './game/customDrops';
import {
  isSaveDirty,
  isSaveSuppressedOnUnload,
  loadSaveFromStorage,
  saveToStorage,
  startAutoSave,
  syncTutorialDoneFromStorage,
} from './game/save';
import { loadSettingsFromStorage } from './game/settings';
import { syncUiSettingsFromStorage } from './game/uiBridge';

async function bootstrap() {
  loadSaveFromStorage();
  syncTutorialDoneFromStorage();
  loadSettingsFromStorage();
  syncUiSettingsFromStorage();
  loadCustomDropsFromStorage();

  setStateSyncListener(applyRemoteSyncState);
  await hydrateFromBackend();
  syncUiSettingsFromStorage();

  createApp(App).mount('#app');
  startAutoSave();

  window.addEventListener('beforeunload', () => {
    if (!isSaveSuppressedOnUnload() && isSaveDirty()) {
      saveToStorage();
    }
    if (hasPendingStateSync()) {
      void flushStateSync(true);
    }
  });
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') {
      if (!isSaveSuppressedOnUnload() && isSaveDirty()) {
        saveToStorage();
      }
      if (hasPendingStateSync()) {
        void flushStateSync(false);
      }
    }
  });
}

void bootstrap();
