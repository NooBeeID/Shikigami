import { get } from 'svelte/store';
import { layout } from '../../lib/stores/layout';
import { findTab } from '../layout/model';

/** Buka tab Chat Layar; bila sudah ada, fokuskan saja. */
export function openScreenChat(): void {
  const hit = findTab(get(layout), (t) => t.kind === 'screen-chat');
  if (hit) {
    layout.activateTab(hit.pane.id, hit.tab.id);
    return;
  }
  layout.openPane({ kind: 'screen-chat', title: 'Chat Layar' });
}
