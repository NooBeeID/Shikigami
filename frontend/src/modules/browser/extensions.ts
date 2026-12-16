import { writable, type Readable } from 'svelte/store';
import type { Component, Snippet } from 'svelte';
import type { Tab } from '../layout/model';

export interface BrowserExtensionProps { pane: Tab; paneId: string }
export type ToolbarExtraComponent = Component<BrowserExtensionProps>;
export type ViewportWrapperComponent = Component<BrowserExtensionProps & { children: Snippet }>;
export interface BrowserExtensions {
  toolbarExtra: ToolbarExtraComponent | null;
  viewportWrapper: ViewportWrapperComponent | null;
}

const state = writable<BrowserExtensions>({ toolbarExtra: null, viewportWrapper: null });

export const browserExtensions: Readable<BrowserExtensions> = { subscribe: state.subscribe };

export function registerToolbarExtra(c: ToolbarExtraComponent): () => void {
  state.update((s) => ({ ...s, toolbarExtra: c }));
  return () => state.update((s) => (s.toolbarExtra === c ? { ...s, toolbarExtra: null } : s));
}

export function registerViewportWrapper(c: ViewportWrapperComponent): () => void {
  state.update((s) => ({ ...s, viewportWrapper: c }));
  return () => state.update((s) => (s.viewportWrapper === c ? { ...s, viewportWrapper: null } : s));
}
