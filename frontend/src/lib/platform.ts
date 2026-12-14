// Deteksi platform dan pintasan keyboard lintas-OS.
//
// macOS memakai ⌘. Di Windows/Linux Ctrl polos dipakai terminal/readline
// (Ctrl+B, Ctrl+D, Ctrl+K, Ctrl+T), jadi pintasan aplikasi memakai Ctrl+Shift
// (gaya Windows Terminal); varian "extra" memakai Ctrl+Shift+Alt.

import { isWeb } from './ipc';

export const isMac: boolean =
  typeof navigator !== 'undefined' &&
  /Mac|iPhone|iPad/i.test(navigator.platform || navigator.userAgent);

export const isWindows: boolean =
  typeof navigator !== 'undefined' && /Win/i.test(navigator.platform || navigator.userAgent);

export type ModExtra = 'shift' | 'alt';

/** Cocokkan pintasan aplikasi: ⌘+key (mac) atau Ctrl+Shift+key (lainnya). */
export function matchMod(e: KeyboardEvent, code: string, extra?: ModExtra): boolean {
  if (e.code !== code) return false;
  if (isMac) {
    return e.metaKey && !e.ctrlKey && e.shiftKey === (extra === 'shift') && e.altKey === (extra === 'alt');
  }
  return e.ctrlKey && !e.metaKey && e.shiftKey && e.altKey === (extra !== undefined);
}

/** Label pintasan untuk UI: pilih teks sesuai OS. */
export function hint(mac: string, other: string, web?: string): string {
  if (web !== undefined && isWeb) return web;
  return isMac ? mac : other;
}
