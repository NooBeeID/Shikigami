// Klien frontend untuk host remote (SSH). Semua logika koneksi ada di Bridge (Go);
// modul ini hanya membungkus pemanggilan dan menyimpan status untuk UI.
import { derived, get, writable, type Readable } from 'svelte/store';

export interface RemoteHost {
  name: string;
  target: string;
  port?: number;
  identity?: string;
  os?: string;
  arch?: string;
  binPath?: string;
}

export interface HostState {
  active: string; // '' = mesin ini
  state: 'connected' | 'connecting' | 'disconnected';
  error?: string;
  reconnected?: boolean;
}

interface HostBridge {
  HostList(): Promise<RemoteHost[]>;
  HostStatus(): Promise<HostState>;
  HostConnect(name: string): Promise<HostState>;
  HostInstall(h: RemoteHost, force: boolean): Promise<RemoteHost>;
  HostSave(h: RemoteHost): Promise<void>;
  HostRemove(name: string): Promise<void>;
  HostTest(name: string): Promise<Record<string, unknown>>;
}

function bridge(): HostBridge | undefined {
  return (window as any).go?.main?.Bridge as HostBridge | undefined;
}

function need(): HostBridge {
  const b = bridge();
  if (!b?.HostList) throw new Error('fitur remote hanya tersedia di aplikasi desktop');
  return b;
}

function wrap<T>(p: Promise<T>): Promise<T> {
  return p.catch((e) => {
    throw e instanceof Error ? e : new Error(String(e));
  });
}

export const hostState = writable<HostState>({ active: '', state: 'connected' });
export const isRemote: Readable<boolean> = derived(hostState, (s) => s.active !== '');
export const hosts = writable<RemoteHost[]>([]);

export function remoteActive(): boolean {
  return get(hostState).active !== '';
}

export async function refreshHosts(): Promise<void> {
  const b = bridge();
  if (!b?.HostList) return;
  hosts.set((await wrap(b.HostList())) ?? []);
}

export async function refreshHostState(): Promise<void> {
  const b = bridge();
  if (!b?.HostStatus) return;
  hostState.set(await wrap(b.HostStatus()));
}

const REOPEN_KEY = 'shikigami.reopenWorkspace';
let reopenProvider: (() => string | null) | null = null;

/** App mendaftarkan fungsi yang mengembalikan id workspace aktif, agar dibuka lagi setelah reload. */
export function setReopenProvider(fn: () => string | null): void {
  reopenProvider = fn;
}

/** Id workspace yang harus dibuka lagi setelah reload karena tersambung ulang (sekali pakai). */
export function takeReopenWorkspace(): string | null {
  try {
    const v = sessionStorage.getItem(REOPEN_KEY);
    sessionStorage.removeItem(REOPEN_KEY);
    return v;
  } catch {
    return null;
  }
}

function reloadUI(keepWorkspace: boolean): void {
  if (keepWorkspace) {
    try {
      const id = reopenProvider?.();
      if (id) sessionStorage.setItem(REOPEN_KEY, id);
    } catch { /* abaikan */ }
  }
  window.location.reload();
}

/** Pindah host lalu muat ulang UI agar seluruh state berasal dari daemon yang baru. */
export async function connectHost(name: string): Promise<void> {
  const st = await wrap(need().HostConnect(name));
  hostState.set(st);
  reloadUI(false);
}

export const installHost = (h: RemoteHost, force = false): Promise<RemoteHost> => wrap(need().HostInstall(h, force));
export const saveHost = (h: RemoteHost): Promise<void> => wrap(need().HostSave(h));
export const removeHost = (name: string): Promise<void> => wrap(need().HostRemove(name));
export const testHost = (name: string): Promise<Record<string, unknown>> => wrap(need().HostTest(name));

export function onInstallProgress(fn: (name: string, line: string) => void): () => void {
  const rt = (window as any).runtime;
  if (!rt?.EventsOn) return () => {};
  return rt.EventsOn('host:install', (ev: { name: string; line: string }) => {
    if (ev && typeof ev.line === 'string') fn(ev.name, ev.line);
  });
}

// Status koneksi dari Go. Setelah tersambung ulang, muat ulang UI: langganan event
// dan attach terminal dibangun ulang dari daemon (scrollback diputar ulang).
const rt = (window as any).runtime;
if (rt?.EventsOn) {
  rt.EventsOn('host:state', (s: HostState) => {
    if (!s) return;
    hostState.set(s);
    if (s.reconnected) reloadUI(true);
  });
}
void refreshHostState();

// ---- pemilih folder remote ----

export interface BrowseEntry { name: string; path: string }
export interface BrowseResult { path: string; parent: string; home: string; sep: string; os: string; entries: BrowseEntry[] }

export interface PickRequest {
  resolve: (path: string | null) => void;
}
export const pickRequest = writable<PickRequest | null>(null);

/** Buka pemilih folder untuk server aktif; resolve null bila dibatalkan. */
export function pickRemoteDirectory(): Promise<string | null> {
  return new Promise((resolve) => {
    pickRequest.set({
      resolve: (p) => {
        pickRequest.set(null);
        resolve(p);
      },
    });
  });
}
