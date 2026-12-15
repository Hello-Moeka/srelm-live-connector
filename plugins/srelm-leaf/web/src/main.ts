import { createApp } from 'vue';
import App from './App.vue';
import './style.css';
import './styles/herbarium.css';
import { hydrateFromBackend } from './bridge/hydrate';
import { flushStateSync } from './bridge/persistence';
import { loadCustomDropsFromStorage } from './game/customDrops';
import { loadSaveFromStorage, saveToStorage, syncTutorialDoneFromStorage } from './game/save';
import { loadSettingsFromStorage } from './game/settings';
import { syncUiSettingsFromStorage } from './game/uiBridge';

async function bootstrap() {
  loadSaveFromStorage();
  syncTutorialDoneFromStorage();
  loadSettingsFromStorage();
  syncUiSettingsFromStorage();
  loadCustomDropsFromStorage();

  await hydrateFromBackend();
  syncUiSettingsFromStorage();

  createApp(App).mount('#app');

  window.addEventListener('beforeunload', () => {
    saveToStorage();
    void flushStateSync(true);
  });
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') {
      saveToStorage();
      void flushStateSync(true);
    }
  });
}

void bootstrap();
