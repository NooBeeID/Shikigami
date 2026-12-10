import './zoom.css';
import { readable, type Readable } from 'svelte/store';
import { onMenuEvent, getAppConfig, setAppConfig } from '../appmenu';
import { isMac } from '../../lib/platform';
import { isWeb } from '../../lib/ipc';
import { setTerminalUiZoom } from '../terminal/font-scale';

const MIN = 50;
const MAX = 300;
const STEP = 10;
const DEFAULT = 100;
const PERSIST_DELAY_MS = 300;

let percent = DEFAULT;
let setStore: ((v: number) => void) | null = null;

export const zoomPercent: Readable<number> = readable(DEFAULT, (set) => {
  setStore = set;
  set(percent);
  return () => {
    setStore = null;
  };
});

export function getZoomPercent(): number {
  return percent;
}

function clamp(n: number): number {
  if (!Number.isFinite(n)) return DEFAULT;
  return Math.min(MAX, Math.max(MIN, Math.round(n)));
}

function applyZoom(next: number): void {
  percent = clamp(next);
  setStore?.(percent);
  if (!isMac) {
    // WebView2 (Chromium modern) memakai CSS zoom terstandar: getBoundingClientRect,
    // clientX, dan elementFromPoint tetap satu ruang koordinat, jadi aman dipakai.
    document.documentElement.style.zoom = String(percent / 100);
    // xterm menghitung baris dari mouse dengan ukuran sel tanpa zoom, sehingga di bawah
    // CSS zoom seleksi meleset. Host terminal di-counter-zoom (lihat TerminalTab) dan
    // fontnya diskalakan lewat sini.
    document.documentElement.style.setProperty('--ui-zoom', String(percent / 100));
    setTerminalUiZoom(percent / 100);
    return;
  }
  // macOS: zoom native webview (WKWebView.pageZoom); bukan CSS zoom, agar koordinat konsisten.
  try {
    (window as any).go?.main?.Bridge?.SetPageZoom?.(percent);
  } catch {
    /* di luar Wails: abaikan */
  }
}

let persistTimer: ReturnType<typeof setTimeout> | undefined;
function schedulePersist(): void {
  if (persistTimer !== undefined) clearTimeout(persistTimer);
  persistTimer = setTimeout(() => {
    persistTimer = undefined;
    void setAppConfig({ zoom: percent }).catch(() => {});
  }, PERSIST_DELAY_MS);
}

function step(action: 'in' | 'out' | 'reset'): void {
  const next = clamp(action === 'in' ? percent + STEP : action === 'out' ? percent - STEP : DEFAULT);
  if (next === percent) return;
  applyZoom(next);
  schedulePersist();
}

onMenuEvent('menu:zoom', (p) => step(p.action));

// Windows/Linux: akselerator menu Wails untuk "=" tidak andal, jadi tangani di JS.
// Di browser: zoom dikelola browser (Ctrl +/-), jadi pintasan ini tidak dipasang.
if (!isMac && !isWeb && typeof window !== 'undefined') {
  window.addEventListener(
    'keydown',
    (e) => {
      if (!e.ctrlKey || e.altKey || e.metaKey) return;
      const action =
        e.key === '=' || e.key === '+' ? 'in' : e.key === '-' || e.key === '_' ? 'out' : e.key === '0' ? 'reset' : null;
      if (!action) return;
      e.preventDefault();
      e.stopPropagation();
      step(action);
    },
    true,
  );
}

void (isWeb ? Promise.resolve({ zoom: DEFAULT }) : getAppConfig())
  .then((cfg) => {
    if (persistTimer === undefined && percent === DEFAULT) applyZoom(cfg.zoom);
  })
  .catch(() => {});
