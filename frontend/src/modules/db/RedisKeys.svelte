<script lang="ts">
  import { untrack } from 'svelte';
  import { browse, errMsg, type BrowseItem, type DbConn } from './client';
  import { fmtTTL } from './format';
  import { openTarget } from './tree';
  import Glyph from './Glyph.svelte';

  let { conn, db, depth = 1 }: { conn: DbConn; db: string; depth?: number } = $props();

  let pattern = $state('');
  let applied = $state('');
  let keys = $state<BrowseItem[]>([]);
  let cursor = $state<string>('');
  let loading = $state(false);
  let loaded = $state(false);
  let err = $state<string | null>(null);
  let seq = 0;

  async function load(reset: boolean) {
    if (loading) return;
    const my = ++seq;
    loading = true;
    err = null;
    if (reset) {
      keys = [];
      cursor = '';
      applied = pattern.trim();
    }
    try {
      const r = await browse(conn.id, { op: 'keys', database: db, pattern: applied || '*', cursor: reset ? '' : cursor, count: 200 });
      if (my !== seq) return;
      const seen = new Set(keys.map((k) => k.name));
      keys = [...keys, ...r.items.filter((k) => !seen.has(k.name))];
      cursor = r.nextCursor ?? '';
      loaded = true;
    } catch (e) {
      if (my === seq) err = errMsg(e);
    } finally {
      if (my === seq) loading = false;
    }
  }

  $effect(() => {
    untrack(() => void load(true));
    return () => {
      seq++;
    };
  });

  function submit(e: Event) {
    e.preventDefault();
    loading = false;
    void load(true);
  }

  const pad = $derived(`${6 + depth * 12}px`);
</script>

<div class="keys">
  <form class="search" style:padding-left={pad} onsubmit={submit}>
    <input type="text" placeholder="Pola, mis. user:*" bind:value={pattern} aria-label="Pola pencarian key" spellcheck="false" />
    <button type="submit" disabled={loading}>Cari</button>
  </form>
  {#if err}
    <div class="info error" style:padding-left={pad} role="alert">{err}</div>
  {/if}
  {#each keys as k (k.name)}
    <button type="button" class="key" style:padding-left={pad} title={`${k.name}\n${k.meta?.type ?? ''} · ${fmtTTL(k.meta?.ttl)}`} onclick={() => openTarget(conn, { t: 'key', db, key: k.name }, k.name)}>
      <span class="gl"><Glyph name="key" /></span>
      <span class="txt">{k.name}</span>
      <span class="type" data-type={k.meta?.type}>{k.meta?.type}</span>
      {#if k.meta?.ttl !== undefined && k.meta.ttl >= 0}<span class="ttl">{fmtTTL(k.meta.ttl)}</span>{/if}
    </button>
  {/each}
  {#if loading}
    <div class="info" style:padding-left={pad}>Memindai...</div>
  {:else if loaded && keys.length === 0 && !err}
    <div class="info" style:padding-left={pad}>Tidak ada key{applied ? ' yang cocok' : ''}</div>
  {/if}
  {#if cursor && !loading}
    <button type="button" class="more" style:margin-left={pad} onclick={() => void load(false)}>Muat lebih banyak</button>
  {/if}
</div>

<style>
  .search { display: flex; gap: 4px; padding: 3px 6px 3px 0; }
  .search input { flex: 1; min-width: 0; padding: 2px 6px; font-size: 12px; }
  .search button { padding: 2px 8px; font-size: 12px; }
  .key { display: flex; align-items: center; gap: 6px; width: 100%; min-height: 22px; padding: 1px 6px 1px 0; border: 0; background: transparent; text-align: left; font-size: 12px; border-radius: 4px; }
  .key:hover:not(:disabled) { background: var(--bg-hover); }
  .gl { flex: none; display: inline-flex; color: var(--fg-muted); }
  .txt { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .type { flex: none; font-size: 9.5px; font-weight: 600; padding: 0 4px; line-height: 14px; border-radius: 3px; background: var(--bg-hover); color: var(--fg-muted); }
  .ttl { flex: none; font-size: 10.5px; color: var(--fg-muted); }
  .info { font-size: 12px; color: var(--fg-muted); padding: 3px 6px; }
  .info.error { color: var(--danger); }
  .more { margin: 4px 0 6px; padding: 2px 10px; font-size: 12px; }
</style>
