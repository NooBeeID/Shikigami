// Fungsi murni viewport responsif: clamp, preset, rotate, zoom-to-fit, normalisasi, penyimpanan.
import { DEFAULT_VIEWPORT, PRESETS, findPreset } from './presets';
import type { ViewportConfig, ViewportPresetId, ViewportZoom } from './presets';
import type { BrowserConfig } from '../../layout/model';

export const MIN_SIZE = 200;
export const MAX_SIZE = 3840;

// Batasi ukuran ke [MIN_SIZE, MAX_SIZE]; nilai tak valid menjadi MIN_SIZE.
export function clampSize(n: number): number {
  if (typeof n !== 'number' || !Number.isFinite(n)) return MIN_SIZE;
  return Math.min(MAX_SIZE, Math.max(MIN_SIZE, Math.round(n)));
}

// Terapkan preset; preset 'responsive' mempertahankan ukuran saat ini.
export function applyPreset(cfg: ViewportConfig, id: ViewportPresetId): ViewportConfig {
  const preset = findPreset(id);
  if (!preset) return { ...cfg };
  if (id === 'responsive') return { ...cfg, preset: 'responsive' };
  const w = cfg.rotated ? preset.height : preset.width;
  const h = cfg.rotated ? preset.width : preset.height;
  return { ...cfg, preset: id, width: clampSize(w), height: clampSize(h) };
}

// Tukar lebar/tinggi dan balik flag rotated.
export function rotate(cfg: ViewportConfig): ViewportConfig {
  return { ...cfg, width: cfg.height, height: cfg.width, rotated: !cfg.rotated };
}

// Set ukuran manual (selalu menjadi preset responsive).
export function setSize(cfg: ViewportConfig, w: number, h: number): ViewportConfig {
  return { ...cfg, preset: 'responsive', width: clampSize(w), height: clampSize(h) };
}

// Skala agar viewport (vw x vh) muat di kontainer (cw x ch), dalam [0.1, 1].
export function fitScale(vw: number, vh: number, cw: number, ch: number): number {
  if (![vw, vh, cw, ch].every(Number.isFinite) || vw <= 0 || vh <= 0 || cw <= 0 || ch <= 0) return 1;
  return Math.max(0.1, Math.min(cw / vw, ch / vh, 1));
}

export function effectiveScale(cfg: ViewportConfig, cw: number, ch: number): number {
  if (cfg.zoom === 'fit') return fitScale(cfg.width, cfg.height, cw, ch);
  return cfg.zoom / 100;
}

function parseZoom(v: unknown): ViewportZoom | undefined {
  if (v === 'fit') return 'fit';
  const n = typeof v === 'string' && v.trim() !== '' ? Number(v) : v;
  if (n === 50 || n === 75 || n === 100) return n;
  return undefined;
}

// Normalisasi data tak terpercaya menjadi ViewportConfig valid (selalu objek baru).
export function normalizeViewport(raw: unknown): ViewportConfig {
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) return { ...DEFAULT_VIEWPORT };
  const r = raw as Record<string, unknown>;
  const preset =
    typeof r.preset === 'string' && PRESETS.some((p) => p.id === r.preset)
      ? (r.preset as ViewportPresetId)
      : DEFAULT_VIEWPORT.preset;
  const dim = (v: unknown, def: number): number =>
    typeof v === 'number' && Number.isFinite(v) ? clampSize(v) : def;
  return {
    preset,
    width: dim(r.width, DEFAULT_VIEWPORT.width),
    height: dim(r.height, DEFAULT_VIEWPORT.height),
    rotated: typeof r.rotated === 'boolean' ? r.rotated : DEFAULT_VIEWPORT.rotated,
    zoom: parseZoom(r.zoom) ?? DEFAULT_VIEWPORT.zoom,
  };
}

// Gabungkan viewport ke browserConfig tanpa menghapus field lain.
export function mergeViewport(current: BrowserConfig | undefined, cfg: ViewportConfig): BrowserConfig {
  return { ...current, viewport: { ...cfg } };
}

export interface ViewportSaver { save(cfg: ViewportConfig): void; flush(): void; cancel(): void }

// Penyimpan ber-debounce; getCurrent dibaca saat menulis.
export function createViewportSaver(
  write: (browserConfig: BrowserConfig) => void,
  getCurrent: () => BrowserConfig | undefined,
  delayMs = 200,
): ViewportSaver {
  let pending: ViewportConfig | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;

  const clear = () => {
    if (timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  };
  const commit = () => {
    if (pending === null) return;
    const cfg = pending;
    pending = null;
    write(mergeViewport(getCurrent(), cfg));
  };

  return {
    save(cfg) {
      pending = cfg;
      clear();
      timer = setTimeout(() => {
        timer = null;
        commit();
      }, delayMs);
    },
    flush() {
      clear();
      commit();
    },
    cancel() {
      clear();
      pending = null;
    },
  };
}
