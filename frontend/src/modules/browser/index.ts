import { registerPaneKind } from '../layout/registry';
import { registerPaletteAction } from '../palette/registry';
import { layout } from '../../lib/stores/layout';
import type { Tab } from '../layout/model';
import BrowserTab from './BrowserTab.svelte';
import { hostOf, normalizeUrl } from './client';

// Modul dimuat otomatis lewat import.meta.glob('./modules/*/index.ts'); tidak ada edit di main.ts.

registerPaneKind({
  kind: 'browser',
  component: BrowserTab,
  titleFor: (t: Tab) => t.title || hostOf(t.url) || 'Browser',
});

registerPaletteAction({
  id: 'browser.open-url',
  title: 'Open URL in Browser',
  hint: 'Browser',
  keywords: ['browser', 'url', 'web', 'localhost', 'preview'],
  run: () => {
    const raw = window.prompt('Buka URL di browser internal:', 'http://localhost:');
    if (raw === null) return;
    const url = normalizeUrl(raw);
    if (!url || url === 'http://localhost:') return;
    layout.openPane({ kind: 'browser', url, title: hostOf(url) || 'Browser' });
  },
});
