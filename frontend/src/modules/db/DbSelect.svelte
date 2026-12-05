<script lang="ts">
  import { untrack } from 'svelte';
  import { browse, type DbConn } from './client';

  let { conn, value = $bindable(''), onchange, label = 'Database' }: { conn: DbConn; value?: string; onchange?: (v: string) => void; label?: string } = $props();

  let names = $state<{ value: string; label: string }[]>([]);
  let failed = $state(false);

  $effect(() => {
    const c = conn;
    untrack(() => {
      void (async () => {
        try {
          const r = await browse(c.id, { op: 'databases' });
          names = r.items.map((d) => ({ value: d.name, label: c.kind === 'redis' ? `db${d.name}${d.meta?.keys ? ` (${d.meta.keys})` : ''}` : d.name }));
          failed = false;
        } catch {
          failed = true;
        }
      })();
    });
  });

  const options = $derived(value && !names.some((n) => n.value === value) ? [{ value, label: value }, ...names] : names);
</script>

<label class="ds" title={failed ? 'Daftar database tidak bisa dimuat' : label}>
  <span class="lb">{label}</span>
  <select bind:value onchange={() => onchange?.(value)}>
    {#if !value}<option value="">(bawaan)</option>{/if}
    {#each options as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
  </select>
</label>

<style>
  .ds { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--fg-muted); }
  select { font: inherit; font-size: 12.5px; color: var(--fg); background: var(--bg); border: 1px solid var(--border); border-radius: 4px; padding: 3px 6px; max-width: 200px; }
</style>
