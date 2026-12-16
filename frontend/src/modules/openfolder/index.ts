import './drop.css';
import { registerPanel } from '../../lib/registry';
import { onMenuEvent } from '../appmenu';
import { isMac, matchMod } from '../../lib/platform';
import Toast from './Toast.svelte';
import { isWeb } from '../../lib/ipc';
import { handleOpenFolder, handleNewWorkspaceFromFolder, handleDropped } from './logic';

registerPanel({ id: 'openfolder-toast', area: 'statusbar', component: Toast, order: 90 });
onMenuEvent('menu:open-folder', () => { void handleOpenFolder(); });
onMenuEvent('menu:new-workspace-from-folder', () => { void handleNewWorkspaceFromFolder(); });
// Wails v2: listener dragover/drop (termasuk preventDefault agar webview tidak membuka file
// yang dijatuhkan) baru terpasang bila JS memanggil runtime.OnFileDrop. Sisi Go
// (runtime.OnFileDrop di app/dialog.go) hanya menerima event path-nya. Callback ini kosong.
if (!isWeb && typeof window !== 'undefined') {
  try {
    (window as any).runtime?.OnFileDrop?.(() => {}, true);
  } catch {
    /* di luar Wails: abaikan */
  }
}
onMenuEvent('files:dropped', (p) => { void handleDropped(p); });

// Windows/Linux: pintasan Open Folder ditangani JS (menu native Windows dihilangkan).
if (!isMac && typeof window !== 'undefined') {
  window.addEventListener(
    'keydown',
    (e) => {
      const open = matchMod(e, 'KeyO');
      const newWs = matchMod(e, 'KeyO', 'alt');
      if (!open && !newWs) return;
      e.preventDefault();
      e.stopPropagation();
      if (e.repeat) return;
      void (newWs ? handleNewWorkspaceFromFolder() : handleOpenFolder());
    },
    true,
  );
}
