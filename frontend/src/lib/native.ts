// Fungsi yang berbeda antara aplikasi desktop (Wails) dan browser. Modul memanggil
// ini, bukan window.runtime / window.go langsung.
import { isWeb } from './ipc';

/** Buka URL di browser sistem (desktop) atau tab baru (web). */
export function openURL(url: string): void {
  if (isWeb) {
    window.open(url, '_blank', 'noopener,noreferrer');
    return;
  }
  const open = (window as any).runtime?.BrowserOpenURL;
  if (typeof open === 'function') open(url);
  else window.open(url, '_blank', 'noopener,noreferrer');
}
