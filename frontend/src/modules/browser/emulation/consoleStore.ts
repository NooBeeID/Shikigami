import { writable, derived, type Readable, type Writable } from 'svelte/store';
import type { ConsoleEntry } from './types';

export const MAX_ENTRIES = 500;

export interface ConsoleStore {
  entries: Readable<ConsoleEntry[]>;
  errorCount: Readable<number>;
  open: Writable<boolean>;
  push(e: ConsoleEntry): void;
  clear(): void;
}

const stores = new Map<string, ConsoleStore>();

export function consoleFor(tabId: string): ConsoleStore {
  let s = stores.get(tabId);
  if (s) return s;
  const list = writable<ConsoleEntry[]>([]);
  const open = writable(false);
  s = {
    entries: { subscribe: list.subscribe },
    errorCount: derived(list, (l) => l.filter((e) => e.level === 'error').length),
    open,
    push(e) {
      list.update((l) => {
        const n = l.length >= MAX_ENTRIES ? l.slice(l.length - MAX_ENTRIES + 1) : l.slice();
        n.push(e);
        return n;
      });
    },
    clear() {
      list.set([]);
    },
  };
  stores.set(tabId, s);
  return s;
}

export function dropConsole(tabId: string): void {
  stores.delete(tabId);
}
