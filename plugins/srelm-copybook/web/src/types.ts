export interface InkPoint {
  x: number; // 0..1000 normalized
  y: number; // 0..1000 normalized
  w: number; // relative stroke width (0..1000 space)
}

export interface InkStroke {
  points: InkPoint[];
  color?: string;
}

export interface CopybookChar {
  id: string;
  char: string;
  kind: "hanzi" | "ascii" | "punct";
  writable: boolean;
  strokes?: number;
  status: "pending" | "done" | "skipped" | "punct";
  inkStrokes?: InkStroke[];
}

export interface CopybookCard {
  id: string;
  uid: number;
  uname: string;
  face?: string;
  proxyFace?: string;
  sourceLabel: string;
  targetCount: number;
  collectedCount: number;
  collecting: boolean;
  createdAt: string;
  updatedAt: string;
  chars: CopybookChar[];
}

export interface HistoryWork {
  id: string;
  uid: number;
  uname: string;
  face?: string;
  proxyFace?: string;
  sourceLabel: string;
  targetCount: number;
  doneCount: number;
  skippedCount: number;
  createdAt: string;
  completedAt: string;
  chars: CopybookChar[];
}

export interface CustomFontMeta {
  fileName: string;
  mime: string;
  url: string;
}

export interface CopybookSettings {
  judgeMode: "coverage" | "stroke";
  coverageThreshold: number;
  outRatioLimit: number;
  enableOutPenalty: boolean;
  maxStrokes: number;
  brushWidth: number;
  inkColor: string;
  fontFamily: string;
  showStrokeGuide: boolean;
  obsLayout: "full" | "compact";
  obsOrientation: "landscape" | "portrait";
  obsTheme: "transparent" | "paper";
  alwaysOnTop: boolean;
}

export interface RuleUserFilter {
  enabled: boolean;
  uids?: number[];
}

export interface RuleMatch {
  text?: string;
  textMode?: "contains" | "exact";
  giftName?: string;
  minQuantity?: number;
  guardLevel?: number;
  minAmount?: number;
  interactType?: number;
}

export interface RuleAction {
  type: "add" | "subtract" | "set" | "reset";
  value?: number;
  allowNegative: boolean;
}

export interface Rule {
  id: string;
  title: string;
  enabled: boolean;
  event: "danmu" | "gift" | "guard" | "superchat" | "interact";
  userFilter: RuleUserFilter;
  match: RuleMatch;
  action: RuleAction;
}

export interface RuntimeSnapshot {
  revision: number;
  settings: CopybookSettings;
  queue: CopybookCard[];
  activeCardId: string;
  activeCharIndex: number;
  history: HistoryWork[];
  totalCompletedChars: number;
  rules: Rule[];
  customFont?: CustomFontMeta;
  clients: number;
  eventsReceived: number;
  windowVisible: boolean;
  browserSourceUrl: string;
  isDesktop: boolean;
}

export interface StrokeCharData {
  strokes: string[];
  medians: number[][][];
}

export interface LiveStrokePayload {
  cardId: string;
  charIndex: number;
  strokeIndex: number;
  strokes: InkStroke[];
  activePoint?: InkPoint;
}
