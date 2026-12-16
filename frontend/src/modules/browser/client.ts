import { call } from '../../lib/ipc';

export interface BrowserSession { sessionId: string; proxyUrl: string }

export function openBrowser(url: string): Promise<BrowserSession> {
  return call<BrowserSession>('browser.open', { url });
}

export async function closeBrowser(sessionId: string): Promise<void> {
  await call('browser.close', { sessionId });
}

// Normalisasi input address bar: tanpa skema ditambah http://. Skema lain
// (javascript:, data:, mailto:) dibiarkan agar ditolak server sebagai URL tidak valid.
export function normalizeUrl(input: string): string {
  const s = input.trim();
  if (!s) return '';
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(s)) return s;
  const m = /^[a-zA-Z][a-zA-Z0-9+.-]*:(.*)$/.exec(s);
  if (m && !/^\d+(\/|\?|#|$)/.test(m[1])) return s;
  return 'http://' + s;
}

export function hostOf(url: string | undefined): string {
  try {
    return new URL(url ?? '').host;
  } catch {
    return '';
  }
}
