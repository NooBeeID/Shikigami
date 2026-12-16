import { registerPanel } from '../../lib/registry';
import { registerSettingsPage } from './pages';
import ConnectorsPlaceholder from './ConnectorsPlaceholder.svelte';
import McpPage from './McpPage.svelte';
import PresetsPage from './PresetsPage.svelte';
import AboutPage from './AboutPage.svelte';
import SettingsModal from './SettingsModal.svelte';
import './agents';
import './browser';

// Tiket 02 menimpa halaman `connectors` lewat registerSettingsPage (id sama).
registerSettingsPage({ id: 'connectors', title: 'Connector', order: 10, component: ConnectorsPlaceholder });
registerSettingsPage({ id: 'presets', title: 'Launch Preset', order: 17, component: PresetsPage });
registerSettingsPage({ id: 'mcp', title: 'MCP', order: 20, component: McpPage });
registerSettingsPage({ id: 'about', title: 'Tentang', order: 90, component: AboutPage });
registerPanel({ id: 'settings-modal', area: 'statusbar', order: 95, component: SettingsModal });

export { openSettings, closeSettings, settingsOpen, activePage } from './store';
export { registerSettingsPage, settingsPages } from './pages';
export type { SettingsPageSpec } from './pages';
export { default as Modal } from './Modal.svelte';
export { default as SettingsModal } from './SettingsModal.svelte';
