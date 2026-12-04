import { registerSettingsPage } from '../settings';
import RemotePage from './RemotePage.svelte';

registerSettingsPage({ id: 'remote', title: 'Remote (SSH)', order: 15, component: RemotePage });

export { default as HostSwitcher } from './HostSwitcher.svelte';
export { default as ConnectionBanner } from './ConnectionBanner.svelte';
export { default as RemoteFolderPicker } from './RemoteFolderPicker.svelte';
export { hostState, isRemote, pickRemoteDirectory, remoteActive } from './host';
