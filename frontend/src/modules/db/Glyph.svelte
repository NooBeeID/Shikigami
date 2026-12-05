<script lang="ts">
  import type { Glyph } from './tree';
  let { name }: { name: Glyph } = $props();
</script>

<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  {#if name === 'database' || name === 'redisdb'}
    <ellipse cx="8" cy="4" rx="5" ry="2" /><path d="M3 4v8c0 1.1 2.2 2 5 2s5-.9 5-2V4" /><path d="M3 8c0 1.1 2.2 2 5 2s5-.9 5-2" />
  {:else if name === 'schema'}
    <path d="M2 4h5l1.5 1.5H14V12H2z" />
  {:else if name === 'table'}
    <rect x="2" y="3" width="12" height="10" rx="1" /><path d="M2 7h12M6 3v10" />
  {:else if name === 'view'}
    <path d="M1.5 8S4 3.5 8 3.5 14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8z" /><circle cx="8" cy="8" r="1.8" />
  {:else if name === 'column'}
    <path d="M5 3v10M11 3v10" opacity="0.6" /><path d="M3 8h10" />
  {:else if name === 'collection'}
    <path d="M3 3.5h8v9H3z" /><path d="M5.5 2h8v9" opacity="0.6" />
  {:else if name === 'key'}
    <circle cx="5" cy="8" r="2.5" /><path d="M7.5 8H14M12 8v2.5" />
  {/if}
</svg>
