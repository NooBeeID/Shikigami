import { writable, type Readable } from 'svelte/store';
import type { Component, Snippet } from 'svelte';
import type { Tab } from '../layout/model';

export interface BrowserExtensionProps { pane: Tab; paneId: string }
export type ToolbarExtraComponent = Component<BrowserExtensionProps>;
export type ViewportWrapperComponent = Component<BrowserExtensionProps & { children: Snippet }>;
export interface BrowserExtensions {
  toolbarExtra: ToolbarExtraComponent | null;
  viewportWrapper: ViewportWrapperComponent | null;
  toolbarExtras: ToolbarExtraComponent[];
  belowViewport: ToolbarExtraComponent[];
}

const state = writable<BrowserExtensions>({ toolbarExtra: null, viewportWrapper: null, toolbarExtras: [], belowViewport: [] });

export const browserExtensions: Readable<BrowserExtensions> = { subscribe: state.subscribe };

export function registerToolbarExtra(c: ToolbarExtraComponent): () => void {
  state.update((s) => ({ ...s, toolbarExtra: c }));
  return () => state.update((s) => (s.toolbarExtra === c ? { ...s, toolbarExtra: null } : s));
}

export function registerViewportWrapper(c: ViewportWrapperComponent): () => void {
  state.update((s) => ({ ...s, viewportWrapper: c }));
  return () => state.update((s) => (s.viewportWrapper === c ? { ...s, viewportWrapper: null } : s));
}

// Titik ekstensi epic 06 (emulasi).
export function addToolbarExtra(c: ToolbarExtraComponent): () => void {
  state.update((s) => (s.toolbarExtras.includes(c) ? s : { ...s, toolbarExtras: [...s.toolbarExtras, c] }));
  return () => state.update((s) => ({ ...s, toolbarExtras: s.toolbarExtras.filter((x) => x !== c) }));
}

export function addBelowViewport(c: ToolbarExtraComponent): () => void {
  state.update((s) => (s.belowViewport.includes(c) ? s : { ...s, belowViewport: [...s.belowViewport, c] }));
  return () => state.update((s) => ({ ...s, belowViewport: s.belowViewport.filter((x) => x !== c) }));
}

export type SessionHook = (tab: Tab, session: { sessionId: string; proxyUrl: string }) => Promise<void> | void;
const sessionHooks: SessionHook[] = [];

export function registerSessionHook(h: SessionHook): () => void {
  sessionHooks.push(h);
  return () => {
    const i = sessionHooks.indexOf(h);
    if (i >= 0) sessionHooks.splice(i, 1);
  };
}

export async function runSessionHooks(tab: Tab, session: { sessionId: string; proxyUrl: string }): Promise<void> {
  for (const h of [...sessionHooks]) {
    try {
      await h(tab, session);
    } catch (e) {
      console.warn('session hook gagal', e);
    }
  }
}

const reloadListeners = new Map<string, Set<() => void>>();

export function requestBrowserReload(tabId: string): void {
  const set = reloadListeners.get(tabId);
  if (!set) return;
  for (const fn of [...set]) {
    try {
      fn();
    } catch (e) {
      console.warn('reload listener gagal', e);
    }
  }
}

export function onBrowserReloadRequest(tabId: string, fn: () => void): () => void {
  let set = reloadListeners.get(tabId);
  if (!set) {
    set = new Set();
    reloadListeners.set(tabId, set);
  }
  set.add(fn);
  return () => {
    const cur = reloadListeners.get(tabId);
    if (!cur) return;
    cur.delete(fn);
    if (cur.size === 0) reloadListeners.delete(tabId);
  };
}
