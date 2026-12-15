import { createApp } from 'vue';
import App from './App.vue';
import './style.css';
import './styles/herbarium.css';
import { loadCustomDropsFromStorage } from './game/customDrops';
import { loadSaveFromStorage, saveToStorage, syncTutorialDoneFromStorage } from './game/save';
import { loadSettingsFromStorage } from './game/settings';
import { syncUiSettingsFromStorage } from './game/uiBridge';

loadSaveFromStorage();
syncTutorialDoneFromStorage();
loadSettingsFromStorage();
syncUiSettingsFromStorage();
loadCustomDropsFromStorage();

createApp(App).mount('#app');

window.addEventListener('beforeunload', () => saveToStorage());
document.addEventListener('visibilitychange', () => {
  if (document.visibilityState === 'hidden') {
    saveToStorage();
  }
});
