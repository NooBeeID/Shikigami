/// <reference types="svelte" />
/// <reference types="vite/client" />

declare module '*.svelte' {
  import type { Component } from 'svelte';
  const component: Component<any>;
  export default component;
}

/** Versi aplikasi yang ditanam saat build (vite define). */
declare const __APP_VERSION__: string;
