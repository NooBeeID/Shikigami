import './drop.css';
import { registerPanel } from '../../lib/registry';
import { onMenuEvent } from '../appmenu';
import { isMac, matchMod } from '../../lib/platform';
import Toast from './Toast.svelte';
import { handleOpenFolder, handleNewWorkspaceFromFolder, handleDropped } from './logic';

registerPanel({ id: 'openfolder-toast', area: 'statusbar', component: Toast, order: 90 });
onMenuEvent('menu:open-folder', () => { void handleOpenFolder(); });
onMenuEvent('menu:new-workspace-from-folder', () => { void handleNewWorkspaceFromFolder(); });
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
