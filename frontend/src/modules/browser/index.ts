import { registerPaneKind } from '../layout/registry';
import { registerPaletteAction } from '../palette/registry';
import type { Tab } from '../layout/model';
import BrowserTab from './BrowserTab.svelte';
import { hostOf } from './client';
import { openBrowserTab } from './tabs';
import { registerResponsive } from './responsive';
import { registerEmulation } from './emulation';

// Modul dimuat otomatis lewat import.meta.glob('./modules/*/index.ts'); tidak ada edit di main.ts.

export { openBrowserTab, findBrowserTab, normalizeUrl } from './tabs';
export { historyFor } from './history';
export type { TabHistory, HistoryEntry } from './history';

registerPaneKind({
  kind: 'browser',
  component: BrowserTab,
  titleFor: (t: Tab) => t.title || hostOf(t.url) || 'Browser',
});

registerResponsive();
registerEmulation();

registerPaletteAction({
  id: 'browser.open-url',
  title: 'Open URL in Browser',
  hint: 'Browser',
  keywords: ['browser', 'url', 'web', 'localhost', 'preview'],
  run: () => {
    const raw = window.prompt('Buka URL di browser internal:', 'http://localhost:');
    if (raw === null) return;
    openBrowserTab(raw);
  },
});
