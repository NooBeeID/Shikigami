import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// Versi rilis ditanam saat build (make/CI mengisi VERSION); "dev" bila tidak ada.
const version = process.env.VERSION || 'dev';

export default defineConfig({
  base: './',
  plugins: [svelte()],
  define: { __APP_VERSION__: JSON.stringify(version) },
  build: { outDir: 'dist', emptyOutDir: true },
});
