import type { Readable } from 'svelte/store';
import { inWails } from '../../lib/ipc';
import { listContainers, parseDockerError, type Container, type DockerError } from './client';

export interface ListState {
  status: 'idle' | 'loading' | 'ready' | 'error';
  containers: Container[];
  error: DockerError | null;
  updatedAt: number;
}

const FAST_MS = 4000; // daftar saat Docker sehat
const SLOW_MS = 12000; // saat galat (Docker mati / CLI hilang): jangan membombardir proses

let state: ListState = { status: 'idle', containers: [], error: null, updatedAt: 0 };
const subs = new Set<(s: ListState) => void>();
function set(next: ListState) {
  state = next;
  subs.forEach((fn) => fn(state));
}

export const dockerList: Readable<ListState> = {
  subscribe(fn) {
    fn(state);
    subs.add(fn);
    return () => { subs.delete(fn); };
  },
};

let holders = 0;
let timer: ReturnType<typeof setTimeout> | null = null;
let inFlight: Promise<void> | null = null;
let onVis: (() => void) | null = null;

function visible(): boolean {
  return typeof document === 'undefined' || document.visibilityState === 'visible';
}

/** Muat ulang daftar sekarang (tombol segarkan / setelah aksi). */
export function refreshContainers(): Promise<void> {
  if (!inWails) return Promise.resolve();
  if (inFlight) return inFlight;
  if (state.status === 'idle') set({ ...state, status: 'loading' });
  inFlight = (async () => {
    try {
      const list = await listContainers();
      set({ status: 'ready', containers: list, error: null, updatedAt: Date.now() });
    } catch (e) {
      set({ ...state, status: 'error', error: parseDockerError(e), updatedAt: Date.now() });
    } finally {
      inFlight = null;
    }
  })();
  return inFlight;
}

function schedule() {
  if (timer !== null) { clearTimeout(timer); timer = null; }
  if (holders === 0 || !visible()) return;
  timer = setTimeout(async () => {
    timer = null;
    await refreshContainers();
    schedule();
  }, state.status === 'error' ? SLOW_MS : FAST_MS);
}

/**
 * Mulai polling berkala selama ada pemegang; berhenti saat tab/jendela tersembunyi
 * dan saat pemegang terakhir melepas. Mengembalikan fungsi pelepas.
 */
export function holdContainerPolling(): () => void {
  holders++;
  if (holders === 1) {
    onVis = () => {
      if (visible()) { void refreshContainers().then(schedule); } else schedule();
    };
    document.addEventListener('visibilitychange', onVis);
  }
  if (visible()) void refreshContainers().then(schedule);
  let released = false;
  return () => {
    if (released) return;
    released = true;
    holders--;
    if (holders === 0) {
      if (onVis) document.removeEventListener('visibilitychange', onVis);
      onVis = null;
      if (timer !== null) { clearTimeout(timer); timer = null; }
    }
  };
}
