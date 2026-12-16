import { registerSettingsPage } from '../pages';
import { openSettings } from '../store';
import BrowserSettingsPage from './BrowserSettingsPage.svelte';
import { pendingHost } from './store';
import { validateHostInput } from './client';

// Halaman Browser: kelola allowlist host global proxy browser internal.
registerSettingsPage({ id: 'browser', title: 'Browser', order: 18, component: BrowserSettingsPage });

export function openBrowserSettings(prefillHost?: string): void {
  // Set dulu agar halaman yang baru mount langsung membacanya.
  pendingHost.set(prefillHost ?? null);
  openSettings('browser');
}

const ALLOWED_ORIGIN = /^http:\/\/127\.0\.0\.1:\d+$/;

function onAllowHostMessage(event: MessageEvent): void {
  if (!ALLOWED_ORIGIN.test(event.origin)) return;
  const d = event.data as { src?: unknown; type?: unknown; host?: unknown } | null;
  if (!d || typeof d !== 'object') return;
  if (d.src !== 'shikigami-browser' || d.type !== 'allow-host') return;
  if (typeof d.host !== 'string') return;
  const v = validateHostInput(d.host);
  if (!v.ok) return;
  openBrowserSettings(v.host);
}

if (typeof window !== 'undefined') window.addEventListener('message', onAllowHostMessage);
