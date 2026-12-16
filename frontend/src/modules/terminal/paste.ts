import { isWindows } from '../../lib/platform';
import { call } from '../../lib/ipc';
import { bytesToBase64 } from './terminal-client';

// Jembatan untuk menempelkan teks ke terminal sebuah sesi dari luar komponen
// (mis. saat file dijatuhkan dari Finder ke pane). Memakai term.paste agar
// bracketed paste dihormati oleh program di dalamnya (mis. Claude Code).
const pasters = new Map<string, (text: string) => void>();

export function registerTerminalPaste(sessionId: string, fn: (text: string) => void): () => void {
  pasters.set(sessionId, fn);
  return () => {
    if (pasters.get(sessionId) === fn) pasters.delete(sessionId);
  };
}

// Mengembalikan false bila terminal sesi itu tidak sedang terpasang.
export function pasteToSession(sessionId: string, text: string): boolean {
  const fn = pasters.get(sessionId);
  if (!fn) return false;
  fn(text);
  return true;
}

// POSIX: escape ala Terminal.app (karakter selain yang aman diberi backslash).
export function posixEscapePath(p: string): string {
  return p.replace(/[^A-Za-z0-9_\-.,:@%+=\/~\u0080-\uFFFF]/g, '\\$&');
}

// Windows: backslash dan ':' adalah bagian path, jadi jangan di-escape; bungkus
// dengan tanda kutip ganda bila ada spasi/karakter khusus shell.
export function windowsEscapePath(p: string): string {
  if (/^[A-Za-z0-9_\-.,:@%+=\\\/~\u0080-\uFFFF]+$/.test(p)) return p;
  return '"' + p.replace(/"/g, '') + '"';
}

export function shellEscapePath(p: string, windows: boolean = isWindows): string {
  return windows ? windowsEscapePath(p) : posixEscapePath(p);
}

// Beberapa path dipisah spasi, diakhiri satu spasi agar pengguna bisa lanjut mengetik.
export function formatDroppedPaths(paths: string[]): string {
  return paths.map((p) => shellEscapePath(p)).join(' ') + ' ';
}

const MIME_EXT: Record<string, string> = {
  'image/png': 'png', 'image/jpeg': 'jpg', 'image/gif': 'gif', 'image/webp': 'webp', 'image/bmp': 'bmp', 'application/pdf': 'pdf',
};

function extOfFile(f: File): string {
  const m = /\.([A-Za-z0-9]{1,8})$/.exec(f.name || '');
  return (m ? m[1] : MIME_EXT[f.type] ?? 'bin').toLowerCase();
}

// Simpan file hasil tempel (mis. screenshot di clipboard) ke berkas sementara di sisi daemon
// dan kembalikan path-nya, supaya bisa diketik ke sesi sebagai lampiran.
export async function savePastedFile(f: File): Promise<string> {
  const bytes = new Uint8Array(await f.arrayBuffer());
  const r = await call<{ path: string }>('fs.savePaste', { data: bytesToBase64(bytes), ext: extOfFile(f) });
  return r.path;
}

// File dari event paste (clipboardData.files), kosong bila yang ditempel hanya teks.
export function pastedFiles(e: ClipboardEvent): File[] {
  return Array.from(e.clipboardData?.files ?? []);
}
