import { call } from '../../../lib/ipc';
import { addToolbarExtra, addBelowViewport, registerSessionHook } from '../extensions';
import EmulationControls from './EmulationControls.svelte';
import ConsolePanel from './ConsolePanel.svelte';
import { normalizeProfile, isEmptyProfile } from './profile';
import type { EmulationProfile } from './types';

export { default as EmulationControls } from './EmulationControls.svelte';
export { default as ConsolePanel } from './ConsolePanel.svelte';
export type { EmulationProfile, ConsoleEntry } from './types';
export * from './profile';

export async function applyProfile(sessionId: string, p: EmulationProfile): Promise<void> {
  const n = normalizeProfile(p);
  await call('browser.profile.set', { sessionId, ...n });
}

let registered = false;

export function registerEmulation(): void {
  if (registered) return;
  registered = true;
  addToolbarExtra(EmulationControls);
  addBelowViewport(ConsolePanel);
  registerSessionHook(async (tab, s) => {
    const p = normalizeProfile(tab.browserConfig?.profile);
    if (!isEmptyProfile(p)) await applyProfile(s.sessionId, p);
  });
}
