import { writable, type Readable, type Writable } from 'svelte/store';
import type { Tab } from '../layout/model';
import { openBrowser, closeBrowser } from './client';
import { normalizeUrl, dedupeKey } from './tabs';
import { runSessionHooks } from './extensions';

interface RuntimeSession { sessionId: string; proxyUrl: string }
interface Entry extends RuntimeSession { url: string } // url yang membentuk proxyUrl

// Keadaan runtime per tab (kunci tab.id); tidak pernah ditulis ke layout.
const entries = new Map<string, Entry>();
const stores = new Map<string, Writable<RuntimeSession | null>>();
const pending = new Map<string, { key: string; promise: Promise<RuntimeSession> }>();
const gens = new Map<string, number>(); // dinaikkan oleh releaseSession

function storeOf(tabId: string): Writable<RuntimeSession | null> {
  let s = stores.get(tabId);
  if (!s) {
    s = writable<RuntimeSession | null>(null);
    stores.set(tabId, s);
  }
  return s;
}

function publish(tabId: string, e: Entry | null): void {
  if (e) entries.set(tabId, e);
  else entries.delete(tabId);
  storeOf(tabId).set(e ? { sessionId: e.sessionId, proxyUrl: e.proxyUrl } : null);
}

export function sessionFor(tabId: string): Readable<RuntimeSession | null> {
  return { subscribe: storeOf(tabId).subscribe };
}

export function shouldSuspend(visible: boolean, locked: boolean): boolean {
  return !visible && !locked;
}

// Salinan perilaku openUrl di modules/terminal/links.ts (tanpa mengimpor modul itu).
export function openExternal(url: string): void {
  const rt = (window as unknown as { runtime?: { BrowserOpenURL?: (u: string) => void } }).runtime;
  if (rt?.BrowserOpenURL) rt.BrowserOpenURL(url);
  else window.open(url, '_blank', 'noopener');
}

async function openFor(tabId: string, url: string, key: string, tab: Tab): Promise<RuntimeSession> {
  const gen = gens.get(tabId) ?? 0;
  const cur = entries.get(tabId);
  if (cur && dedupeKey(cur.url) === key) {
    return { sessionId: cur.sessionId, proxyUrl: cur.proxyUrl };
  }
  if (cur) {
    const c = new URL(cur.url);
    const n = new URL(url);
    if (c.origin === n.origin) {
      const suffix = c.pathname + c.search;
      if (cur.proxyUrl.endsWith(suffix)) {
        const proxyUrl = cur.proxyUrl.slice(0, cur.proxyUrl.length - suffix.length) + n.pathname + n.search + n.hash;
        publish(tabId, { sessionId: cur.sessionId, proxyUrl, url });
        return { sessionId: cur.sessionId, proxyUrl };
      }
    }
  }
  const s = await openBrowser(url);
  await runSessionHooks({ ...tab, url }, s);
  if ((gens.get(tabId) ?? 0) !== gen) {
    void closeBrowser(s.sessionId).catch(() => {});
    throw new Error('Sesi dibatalkan.');
  }
  const old = entries.get(tabId);
  publish(tabId, { ...s, url });
  if (old) void closeBrowser(old.sessionId).catch(() => {});
  return { sessionId: s.sessionId, proxyUrl: s.proxyUrl };
}

export async function ensureSession(tab: Tab): Promise<RuntimeSession> {
  const url = tab.url ? normalizeUrl(tab.url) : null;
  if (url === null) throw new Error('URL tidak valid.');
  const key = dedupeKey(url)!;
  const tabId = tab.id;

  const existing = pending.get(tabId);
  if (existing && existing.key === key) return existing.promise;

  const run = async (): Promise<RuntimeSession> => {
    if (existing) await existing.promise.catch(() => {});
    return openFor(tabId, url, key, tab);
  };
  const promise = run();
  const entry = { key, promise };
  pending.set(tabId, entry);
  const clear = () => {
    if (pending.get(tabId) === entry) pending.delete(tabId);
  };
  promise.then(clear, clear);
  return promise;
}

export async function releaseSession(tabId: string): Promise<void> {
  gens.set(tabId, (gens.get(tabId) ?? 0) + 1);
  pending.delete(tabId);
  const e = entries.get(tabId);
  publish(tabId, null);
  if (e) await closeBrowser(e.sessionId).catch(() => {});
}
