import { writable, type Readable } from 'svelte/store';

export interface HistoryEntry { url: string; title: string }
export interface TabHistory { entries: HistoryEntry[]; index: number }
export const MAX_ENTRIES = 100;

export function emptyHistory(): TabHistory {
  return { entries: [], index: -1 };
}

export function current(h: TabHistory): HistoryEntry | null {
  return h.entries[h.index] ?? null;
}

export function canBack(h: TabHistory): boolean {
  return h.index > 0;
}

export function canForward(h: TabHistory): boolean {
  return h.index >= 0 && h.index < h.entries.length - 1;
}

export function push(h: TabHistory, e: HistoryEntry): TabHistory {
  const cur = current(h);
  if (cur && cur.url === e.url) {
    const entries = h.entries.slice();
    entries[h.index] = { url: e.url, title: e.title || cur.title };
    return { entries, index: h.index };
  }
  let entries = [...h.entries.slice(0, h.index + 1), { ...e }];
  if (entries.length > MAX_ENTRIES) entries = entries.slice(entries.length - MAX_ENTRIES);
  return { entries, index: entries.length - 1 };
}

export function replace(h: TabHistory, e: HistoryEntry): TabHistory {
  if (h.index < 0) return push(emptyHistory(), e);
  const entries = h.entries.slice();
  entries[h.index] = { ...e };
  return { entries, index: h.index };
}

export function back(h: TabHistory): TabHistory {
  return canBack(h) ? { entries: h.entries, index: h.index - 1 } : h;
}

export function forward(h: TabHistory): TabHistory {
  return canForward(h) ? { entries: h.entries, index: h.index + 1 } : h;
}

const pushPure = push;
const replacePure = replace;
const backPure = back;
const forwardPure = forward;

function create() {
  const { subscribe, update, set } = writable<TabHistory>(emptyHistory());
  return {
    subscribe,
    push: (e: HistoryEntry) => update((h) => pushPure(h, e)),
    replace: (e: HistoryEntry) => update((h) => replacePure(h, e)),
    back: () => update((h) => backPure(h)),
    forward: () => update((h) => forwardPure(h)),
    reset: () => set(emptyHistory()),
  };
}

const stores = new Map<string, ReturnType<typeof create>>();

export function historyFor(tabId: string): Readable<TabHistory> & {
  push(e: HistoryEntry): void; replace(e: HistoryEntry): void;
  back(): void; forward(): void; reset(): void;
} {
  let s = stores.get(tabId);
  if (!s) {
    s = create();
    stores.set(tabId, s);
  }
  return s;
}

export function dropHistory(tabId: string): void {
  stores.delete(tabId);
}
