import type { EmulationProfile } from './types';
import { findPreset, type ViewportPresetId } from '../responsive/presets';

const MAX_UA = 512;
const MAX_DPR = 5;
// eslint-disable-next-line no-control-regex
const CONTROL_RE = /[\x00-\x1f\x7f]/;

export function isEmptyProfile(p: EmulationProfile | undefined | null): boolean {
  if (!p) return true;
  return !p.userAgent && !p.touch && (!p.dpr || p.dpr <= 0);
}

export function normalizeProfile(raw: unknown): EmulationProfile {
  if (typeof raw !== 'object' || raw === null) return {};
  const r = raw as Record<string, unknown>;
  const out: EmulationProfile = {};
  const ua = r.userAgent;
  if (typeof ua === 'string' && ua !== '' && [...ua].length <= MAX_UA && !CONTROL_RE.test(ua)) {
    out.userAgent = ua;
  }
  if (r.touch === true) out.touch = true;
  const dpr = r.dpr;
  if (typeof dpr === 'number' && Number.isFinite(dpr) && dpr > 0 && dpr <= MAX_DPR) {
    out.dpr = dpr;
  }
  return out;
}

export function profileFromPreset(presetId: string | undefined): EmulationProfile {
  if (!presetId) return {};
  const preset = findPreset(presetId as ViewportPresetId);
  if (!preset) return {};
  const p: EmulationProfile = {};
  if (preset.userAgent) p.userAgent = preset.userAgent;
  if (preset.touch) p.touch = true;
  if (preset.dpr !== 1) p.dpr = preset.dpr;
  return normalizeProfile(p);
}

export function profilesEqual(a: unknown, b: unknown): boolean {
  const x = normalizeProfile(a);
  const y = normalizeProfile(b);
  return x.userAgent === y.userAgent && x.touch === y.touch && x.dpr === y.dpr;
}
