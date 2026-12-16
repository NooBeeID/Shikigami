// Tipe dan data preset device untuk viewport responsif (tanpa Svelte/DOM).
export type ViewportPresetId = 'iphone-se' | 'iphone-15' | 'pixel' | 'ipad' | 'laptop' | 'responsive';
export type ViewportZoom = 'fit' | 50 | 75 | 100;
export interface ViewportConfig { preset: ViewportPresetId; width: number; height: number; rotated: boolean; zoom: ViewportZoom }
export interface DevicePreset { id: ViewportPresetId; label: string; width: number; height: number; dpr: number; userAgent?: string; touch: boolean }

const UA_IPHONE = 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1';
const UA_PIXEL = 'Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36';
const UA_IPAD = 'Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1';

export const PRESETS: DevicePreset[] = [
  { id: 'iphone-se', label: 'iPhone SE', width: 375, height: 667, dpr: 2, userAgent: UA_IPHONE, touch: true },
  { id: 'iphone-15', label: 'iPhone 15', width: 393, height: 852, dpr: 3, userAgent: UA_IPHONE, touch: true },
  { id: 'pixel', label: 'Pixel', width: 412, height: 915, dpr: 2.625, userAgent: UA_PIXEL, touch: true },
  { id: 'ipad', label: 'iPad', width: 820, height: 1180, dpr: 2, userAgent: UA_IPAD, touch: true },
  { id: 'laptop', label: 'Laptop', width: 1280, height: 800, dpr: 1, touch: false },
  { id: 'responsive', label: 'Responsive', width: 390, height: 844, dpr: 1, touch: false },
];

export const DEFAULT_VIEWPORT: ViewportConfig = { preset: 'responsive', width: 390, height: 844, rotated: false, zoom: 'fit' };

// Cari preset berdasarkan id; undefined bila tidak ada.
export function findPreset(id: ViewportPresetId): DevicePreset | undefined {
  return PRESETS.find((p) => p.id === id);
}
