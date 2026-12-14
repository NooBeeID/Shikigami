import { defineConfig } from 'vitest/config';

// Vitest hanya untuk *.test.ts; berkas *.test.mjs lama dijalankan dengan `node --test`.
export default defineConfig({
  test: { include: ['src/**/*.test.ts'], environment: 'node' },
});
