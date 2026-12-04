import { registerSettingsPage } from '../settings';
import { isWeb } from '../../lib/ipc';
import WebPage from './WebPage.svelte';

if (isWeb) registerSettingsPage({ id: 'web', title: 'Akses web', order: 16, component: WebPage });

export { default as WebLogin } from './WebLogin.svelte';
export { default as WebBanner } from './WebBanner.svelte';
