import { writable, type Writable } from 'svelte/store';
import { call } from '../ipc';
import { normalizeList } from './util';

export type PresetProvider = 'claude' | 'codex' | 'shell';

/** Launch preset: nama tampilan + provider dasar + perintah kustom (opsional) + env. */
export interface Preset {
  id: string;
  name: string;
  provider: PresetProvider;
  command?: string;
  env?: Record<string, string>;
}

export interface PresetInput {
  id?: string;
  name: string;
  provider: PresetProvider;
  command: string;
  env: Record<string, string>;
}

export const presets: Writable<Preset[]> = writable<Preset[]>([]);

export async function loadPresets(): Promise<void> {
  const res = await call('presets.list');
  presets.set(normalizeList<Preset>(res, 'presets'));
}

// Galat backend (bahasa Indonesia) diteruskan apa adanya.
export function upsertPreset(input: PresetInput): Promise<Preset> {
  return call<Preset>('presets.upsert', input);
}

export function deletePreset(id: string): Promise<void> {
  return call('presets.delete', { id }).then(() => undefined);
}

/** Pintasan langsung untuk preset ke-n (1..9), urut sesuai daftar. */
export const PRESET_SHORTCUT_MAX = 9;
