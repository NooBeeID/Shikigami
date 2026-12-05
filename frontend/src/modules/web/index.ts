import { registerSettingsPage } from '../settings';
import { isWeb } from '../../lib/ipc';
import WebPage from './WebPage.svelte';
import WebServePage from './WebServePage.svelte';

if (isWeb) registerSettingsPage({ id: 'web', title: 'Akses web', order: 16, component: WebPage });
// Aplikasi desktop: menyalakan dan mengatur server web (tidak di browser, agar tidak mematikan aksesnya sendiri).
if (!isWeb) registerSettingsPage({ id: 'web-serve', title: 'Server web', order: 17, component: WebServePage });

export { default as WebLogin } from './WebLogin.svelte';
export { default as WebBanner } from './WebBanner.svelte';
