import { get } from 'svelte/store';
import { layout } from '../../lib/stores/layout';
import { activeTab, allTabs } from '../layout/model';
import { showToast } from '../openfolder/toast-store';
import { pasteToSession } from '../terminal';
import { copyText } from '../../lib/clipboard';
import { openURL } from '../../lib/native';

export async function copyLink(url: string): Promise<void> {
  const ok = await copyText(url);
  if (ok) showToast('Link disalin');
  else showToast('Gagal menyalin link', 'error');
}

export async function sendToAgent(url: string): Promise<void> {
  const doc = get(layout);
  const focusedPane = allTabs(doc).find(({ pane }) => pane.id === doc.focusId)?.pane;
  const ft = focusedPane ? activeTab(focusedPane) : undefined;
  const target =
    ft && ft.kind === 'terminal' && ft.sessionId
      ? ft
      : allTabs(doc).find(({ tab }) => tab.kind === 'terminal' && tab.sessionId)?.tab;
  if (!target?.sessionId || !pasteToSession(target.sessionId, url + ' ')) {
    showToast('Tidak ada sesi aktif', 'error');
  }
}

export function openInBrowser(url: string): void {
  if (!/^https?:\/\//i.test(url)) {
    showToast('Link tidak valid', 'error');
    return;
  }
  openURL(url);
}
