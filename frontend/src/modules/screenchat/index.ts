import { registerPaneKind } from '../layout/registry';
import { registerPaletteAction } from '../palette/registry';
import { isWindows } from '../../lib/platform';
import { isWeb } from '../../lib/ipc';
import ScreenChatPane from './ScreenChatPane.svelte';
import { openScreenChat } from './open';

export { openScreenChat } from './open';

registerPaneKind({ kind: 'screen-chat', component: ScreenChatPane, titleFor: (t) => t.title || 'Chat Layar' });

// Target pertama: aplikasi desktop Windows.
if (isWindows && !isWeb) {
  registerPaletteAction({
    id: 'screenchat.open',
    title: 'Chat Layar',
    hint: 'Tanya AI tentang layar',
    keywords: ['screen', 'share', 'layar', 'training', 'chat'],
    run: openScreenChat,
  });
}
