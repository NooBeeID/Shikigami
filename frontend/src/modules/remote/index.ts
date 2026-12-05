import { registerSettingsPage } from '../settings';
import { isWeb } from '../../lib/ipc';
import RemotePage from './RemotePage.svelte';

// Mode web berbicara dengan satu daemon (mesin yang menyajikan halaman), jadi tanpa Remote (SSH).
if (!isWeb) registerSettingsPage({ id: 'remote', title: 'Remote (SSH)', order: 15, component: RemotePage });

export { default as HostSwitcher } from './HostSwitcher.svelte';
export { default as ConnectionBanner } from './ConnectionBanner.svelte';
export { default as RemoteFolderPicker } from './RemoteFolderPicker.svelte';
export { hostState, isRemote, pickRemoteDirectory, remoteActive } from './host';
