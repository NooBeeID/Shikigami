// Transport web: UI dibuka dari browser (bukan Wails). JSON-RPC 2.0 lewat WebSocket ke
// daemon yang menyajikan halaman ini. Bentuk call()/onEvent() sama dengan transport Wails
// (lihat ipc.ts), jadi modul tidak perlu tahu mana yang dipakai.
import { writable, get } from 'svelte/store';

/** checking: memeriksa sesi; login: perlu token; connecting/open/closed: status WebSocket. */
export type WebState = 'checking' | 'login' | 'connecting' | 'open' | 'closed';

export const webState = writable<WebState>('checking');

type Pending = { resolve: (v: unknown) => void; reject: (e: Error) => void; timer: ReturnType<typeof setTimeout> };
type Listener = (topic: string, payload: unknown) => void;

const CALL_TIMEOUT_MS = 60_000;
const WAIT_OPEN_MS = 20_000;
const BACKOFF_MIN = 2_000;
const BACKOFF_MAX = 30_000;
const REOPEN_KEY = 'shikigami.reopenWorkspace';

let ws: WebSocket | null = null;
let nextId = 1;
let backoff = BACKOFF_MIN;
let started = false;
let everOpen = false;
let reopenProvider: (() => string | null) | null = null;
const pending = new Map<number, Pending>();
const listeners = new Set<Listener>();
const openWaiters: Array<{ ok: () => void; fail: (e: Error) => void }> = [];

/** App mendaftarkan fungsi yang mengembalikan id workspace aktif, agar dibuka lagi setelah reload. */
export function setWebReopenProvider(fn: () => string | null): void {
  reopenProvider = fn;
}

function wsURL(): string {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${location.host}/ws`;
}

async function sessionOK(): Promise<boolean | null> {
  try {
    const r = await fetch('/api/session', { credentials: 'same-origin', cache: 'no-store' });
    if (r.status === 401) return false;
    return r.ok;
  } catch {
    return null; // server tidak terjangkau
  }
}

function failPending(msg: string): void {
  for (const [id, p] of pending) {
    clearTimeout(p.timer);
    p.reject(new Error(msg));
    pending.delete(id);
  }
}

function flushWaiters(err?: Error): void {
  const ws2 = openWaiters.splice(0);
  for (const w of ws2) (err ? w.fail(err) : w.ok());
}

function reloadAfterReconnect(): void {
  try {
    const id = reopenProvider?.();
    if (id) sessionStorage.setItem(REOPEN_KEY, id);
  } catch { /* abaikan */ }
  location.reload();
}

function scheduleReconnect(): void {
  const wait = backoff;
  backoff = Math.min(backoff * 2, BACKOFF_MAX);
  setTimeout(() => void connect(), wait);
}

async function connect(): Promise<void> {
  webState.set(everOpen ? 'closed' : 'connecting');
  const ok = await sessionOK();
  if (ok === false) {
    webState.set('login');
    flushWaiters(new Error('belum login'));
    return;
  }
  if (ok === null) {
    webState.set('closed');
    scheduleReconnect();
    return;
  }
  const sock = new WebSocket(wsURL());
  ws = sock;
  sock.onopen = () => {
    backoff = BACKOFF_MIN;
    const wasDropped = everOpen;
    everOpen = true;
    webState.set('open');
    flushWaiters();
    // Setelah tersambung ulang, muat ulang UI: langganan dan attach terminal dibangun
    // ulang dari daemon (scrollback diputar ulang), sama seperti di aplikasi desktop.
    if (wasDropped) reloadAfterReconnect();
  };
  sock.onmessage = (ev) => {
    let m: { id?: number; result?: unknown; error?: { message?: string }; method?: string; params?: { topic?: string; payload?: unknown } };
    try { m = JSON.parse(String(ev.data)); } catch { return; }
    if (typeof m.id === 'number') {
      const p = pending.get(m.id);
      if (!p) return;
      pending.delete(m.id);
      clearTimeout(p.timer);
      if (m.error) p.reject(new Error(m.error.message || 'galat RPC'));
      else p.resolve(m.result ?? null);
    } else if (m.method === 'event' && m.params && typeof m.params.topic === 'string') {
      for (const fn of listeners) fn(m.params.topic, m.params.payload);
    }
  };
  sock.onclose = () => {
    if (ws !== sock) return;
    ws = null;
    failPending('koneksi ke daemon terputus');
    if (get(webState) === 'login') return;
    webState.set(everOpen ? 'closed' : 'connecting');
    scheduleReconnect();
  };
  sock.onerror = () => { /* onclose menyusul */ };
}

export function startWeb(): void {
  if (started) return;
  started = true;
  void connect();
}

function whenOpen(): Promise<void> {
  if (ws && ws.readyState === WebSocket.OPEN) return Promise.resolve();
  return new Promise((ok, fail) => {
    const t = setTimeout(() => fail(new Error('tidak bisa terhubung ke daemon')), WAIT_OPEN_MS);
    openWaiters.push({
      ok: () => { clearTimeout(t); ok(); },
      fail: (e) => { clearTimeout(t); fail(e); },
    });
  });
}

export async function webCall<T = unknown>(method: string, params?: unknown): Promise<T> {
  await whenOpen();
  const sock = ws;
  if (!sock || sock.readyState !== WebSocket.OPEN) throw new Error('koneksi ke daemon terputus');
  const id = nextId++;
  return new Promise<T>((resolve, reject) => {
    const timer = setTimeout(() => {
      pending.delete(id);
      reject(new Error(`${method}: waktu habis`));
    }, CALL_TIMEOUT_MS);
    pending.set(id, { resolve: resolve as (v: unknown) => void, reject, timer });
    sock.send(JSON.stringify({ jsonrpc: '2.0', id, method, params: params ?? null }));
  });
}

export function webOnEvent(topicPrefix: string, fn: (topic: string, payload: unknown) => void): () => void {
  const l: Listener = (topic, payload) => {
    if (topic.startsWith(topicPrefix)) fn(topic, payload);
  };
  listeners.add(l);
  return () => { listeners.delete(l); };
}

export async function webLogin(token: string): Promise<void> {
  const r = await fetch('/api/login', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ token }),
  });
  if (r.ok) {
    location.reload();
    return;
  }
  let msg = r.status === 429 ? 'Terlalu banyak percobaan. Tunggu sebentar lalu coba lagi.' : 'Token salah.';
  try {
    const b = await r.json();
    if (b?.error && r.status !== 401) msg = String(b.error);
  } catch { /* pakai pesan bawaan */ }
  throw new Error(msg);
}

export async function webLogout(): Promise<void> {
  try {
    await fetch('/api/logout', { method: 'POST', credentials: 'same-origin' });
  } finally {
    location.reload();
  }
}
