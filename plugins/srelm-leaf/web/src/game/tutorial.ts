import { reactive } from 'vue';
import { markTutorialDone } from './save';

export interface TutorialSpot {
  x: number;
  y: number;
  r: number;
  w?: number;
  h?: number;
}

export interface TutorialStep {
  id: string;
  label: string;
  text: string;
  spawn?: number;
  needPicks?: number;
  thenFill?: boolean;
  spot?: 'leaf' | 'bag' | 'thrown' | 'gold' | 'panel:agility';
  allow: string[];
  autoNextMs?: number;
}

export interface TutorialHost {
  tutorialSpot(key: string): TutorialSpot | null;
  tutorialPickedCount(): number;
  tutorialFillBag(): void;
  tutorialThrownCount(): number;
  tutorialSolvedCount(): number;
  tutorialPanelOpen(): boolean;
  tutorialAgilityLevel(): number;
  tutorialClearLeaves(): void;
  tutorialClosePanel(): void;
  tutorialResetStats(): void;
  tutorialSpawnLeaves(count: number): void;
}

export const TUTORIAL_STEPS: TutorialStep[] = [
  { id: 'pick1', label: '捡树叶', text: '用鼠标点一下树叶，就能捡起来啦', spawn: 1, needPicks: 1, spot: 'leaf', allow: ['pick'] },
  { id: 'pick5', label: '捡树叶', text: '继续点，再捡 4 片试试看', spawn: 4, needPicks: 4, thenFill: true, spot: 'leaf', allow: ['pick'] },
  { id: 'bagFull', label: '袋子满了', text: '袋子装满啦！对着袋子点一下【鼠标右键】', spot: 'bag', allow: ['rightClick'] },
  { id: 'thrown', label: '抛出袋子', text: '袋子飞出去啦，准备接招！', spot: 'thrown', allow: [], autoNextMs: 1400 },
  { id: 'qte', label: '按方向键', text: '照着屏幕提示按键盘方向键，按完就能换金币', spot: 'thrown', allow: ['qte'] },
  { id: 'gold', label: '变成金币', text: '太棒了，换到金币啦！', spot: 'gold', allow: [], autoNextMs: 1600 },
  { id: 'panel', label: '打开升级', text: '按一下 TAB 键（或鼠标滚轮中键），打开商店', spot: 'gold', allow: ['panelToggle'] },
  { id: 'buy', label: '买下敏捷', text: '点一下「敏捷」，把你的捡叶速度升级吧', spot: 'panel:agility', allow: [] },
  { id: 'done', label: '学会啦', text: '全都学会啦！观众送付费礼物就会掉叶子', allow: [], autoNextMs: 2800 },
];

export const tutorialUiState = reactive({
  active: false,
  index: 0,
  total: 0,
  label: '',
  text: '',
});

export const tutorialSpotRef: { current: TutorialSpot | null } = { current: null };
export const tutorialControllerRef: { current: TutorialController | null } = { current: null };

export function syncTutorialOverlay(ctrl: TutorialController | null): void {
  tutorialControllerRef.current = ctrl;
  if (!ctrl || !ctrl.running) {
    if (tutorialUiState.active) {
      tutorialUiState.active = false;
      tutorialUiState.total = 0;
      tutorialUiState.index = 0;
      tutorialUiState.label = '';
      tutorialUiState.text = '';
      tutorialSpotRef.current = null;
    }
    return;
  }
  const prog = ctrl.progress;
  tutorialUiState.active = true;
  tutorialUiState.index = prog.index;
  tutorialUiState.total = prog.total;
  tutorialUiState.label = ctrl.step.label;
  tutorialUiState.text = ctrl.step.text;
  tutorialSpotRef.current = ctrl.spot();
}

export class TutorialController {
  private host: TutorialHost;
  private index = 0;
  private stepElapsed = 0;
  private _running = false;

  constructor(host: TutorialHost) {
    this.host = host;
  }

  get running(): boolean {
    return this._running;
  }

  get step(): TutorialStep {
    return TUTORIAL_STEPS[Math.min(this.index, TUTORIAL_STEPS.length - 1)];
  }

  get progress(): { index: number; total: number } {
    return { index: this.index, total: TUTORIAL_STEPS.length };
  }

  start(): void {
    this.index = 0;
    this._running = true;
    this.enterStep();
  }

  allows(action: string): boolean {
    return this._running ? this.step.allow.includes(action) : true;
  }

  spot(): TutorialSpot | null {
    if (!this._running) return null;
    const key = this.step.spot;
    return key ? this.host.tutorialSpot(key) : null;
  }

  tick(dtMs: number): void {
    if (!this._running) return;
    const step = this.step;
    this.stepElapsed += dtMs;
    if (step.needPicks !== undefined) {
      if (this.host.tutorialPickedCount() >= step.needPicks) {
        if (step.thenFill) this.host.tutorialFillBag();
        this.advance();
      }
      return;
    }
    switch (step.id) {
      case 'bagFull':
        if (this.host.tutorialThrownCount() > 0) this.advance();
        return;
      case 'qte':
        if (this.host.tutorialSolvedCount() > 0) this.advance();
        return;
      case 'panel':
        if (this.host.tutorialPanelOpen()) this.advance();
        return;
      case 'buy':
        if (this.host.tutorialAgilityLevel() > 0) this.advance();
        return;
      default:
        break;
    }
    if (step.autoNextMs !== undefined && this.stepElapsed >= step.autoNextMs) {
      this.advance();
    }
  }

  skip(): void {
    this.finish();
  }

  private advance(): void {
    this.index += 1;
    if (this.index >= TUTORIAL_STEPS.length) {
      this.finish();
      return;
    }
    this.enterStep();
  }

  finish(): void {
    if (!this._running) return;
    this._running = false;
    this.host.tutorialClearLeaves();
    this.host.tutorialClosePanel();
    markTutorialDone();
  }

  private enterStep(): void {
    const step = this.step;
    this.stepElapsed = 0;
    this.host.tutorialResetStats();
    if (step.spawn !== undefined && step.spawn > 0) {
      this.host.tutorialSpawnLeaves(step.spawn);
    }
  }
}
