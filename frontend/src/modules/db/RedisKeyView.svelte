<script lang="ts">
  import { onMount } from 'svelte';
  import { browse, errMsg, type BrowseItem, type DbConn } from './client';
  import { fmtBytes, fmtTTL } from './format';

  let { conn, db, keyName }: { conn: DbConn; db: string; keyName: string } = $props();

  let item = $state<BrowseItem | null>(null);
  let loading = $state(false);
  let err = $state<string | null>(null);

  async function load() {
    if (loading) return;
    loading = true;
    err = null;
    try {
      const r = await browse(conn.id, { op: 'value', database: db, table: keyName });
      item = r.items[0] ?? null;
    } catch (e) {
      err = errMsg(e);
      item = null;
    } finally {
      loading = false;
    }
  }

  onMount(() => void load());

  const meta = $derived(item?.meta ?? {});
  const type = $derived(String(meta.type ?? ''));
  const value = $derived(meta.value as any);
</script>

<div class="kv">
  <div class="hd">
    <span class="name" title={keyName}>{keyName}</span>
    {#if type}<span class="chip">{type}</span>{/if}
    {#if meta.ttl !== undefined}<span class="chip" title="TTL">{fmtTTL(meta.ttl)}</span>{/if}
    {#if meta.size !== undefined && meta.size >= 0}
      <span class="chip" title="Ukuran">{type === 'string' ? fmtBytes(meta.size) : `${meta.size} elemen`}</span>
    {/if}
    <span class="grow"></span>
    <button type="button" onclick={load} disabled={loading}>{loading ? 'Memuat...' : 'Segarkan'}</button>
  </div>
  {#if err}<div class="err" role="alert">{err}</div>{/if}
  {#if item}
    <div class="body">
      {#if meta.unsupported}
        <p class="muted">Tipe <b>{type}</b> belum bisa ditampilkan; gunakan konsol.</p>
      {:else if type === 'string'}
        <pre class="str">{value}</pre>
      {:else if type === 'hash' || type === 'zset'}
        <table>
          <thead><tr><th>{type === 'hash' ? 'Field' : 'Member'}</th><th>{type === 'hash' ? 'Nilai' : 'Skor'}</th></tr></thead>
          <tbody>
            {#each value as pair, i (i)}
              <tr><td class="k">{pair[0]}</td><td>{pair[1]}</td></tr>
            {/each}
          </tbody>
        </table>
      {:else if type === 'list' || type === 'set'}
        <ol class:set={type === 'set'}>
          {#each value as v, i (i)}<li><code>{v}</code></li>{/each}
        </ol>
      {:else if type === 'stream'}
        {#each value as e (e.id)}
          <div class="se">
            <div class="id">{e.id}</div>
            <table><tbody>
              {#each e.fields as f, i (i)}<tr><td class="k">{f[0]}</td><td>{f[1]}</td></tr>{/each}
            </tbody></table>
          </div>
        {/each}
      {/if}
      {#if meta.truncated}<p class="muted">Ringkas: hanya sebagian elemen ditampilkan (maks 100 elemen / 64 KB). Gunakan konsol untuk melihat sisanya.</p>{/if}
    </div>
  {/if}
</div>

<style>
  .kv { display: flex; flex-direction: column; min-height: 0; flex: 1; }
  .hd { display: flex; align-items: center; gap: 8px; padding: 6px 10px; border-bottom: 1px solid var(--border); flex-wrap: wrap; }
  .name { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 13px; font-weight: 600; max-width: 55%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .chip { font-size: 11px; padding: 0 6px; line-height: 17px; border-radius: 4px; background: var(--bg-hover); color: var(--fg-muted); }
  .grow { flex: 1; }
  .hd button { padding: 2px 10px; font-size: 12px; }
  .body { flex: 1; min-height: 0; overflow: auto; padding: 8px 10px 14px; }
  .str { margin: 0; white-space: pre-wrap; word-break: break-word; font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 12.5px; }
  table { border-collapse: collapse; font-size: 12.5px; font-family: ui-monospace, Menlo, Consolas, monospace; width: 100%; }
  th { text-align: left; padding: 3px 8px; background: var(--bg-elev); border-bottom: 1px solid var(--border); font-weight: 600; }
  td { padding: 2px 8px; border-bottom: 1px solid color-mix(in srgb, var(--border) 60%, transparent); word-break: break-word; vertical-align: top; }
  td.k { color: var(--accent); width: 30%; }
  ol { margin: 0; padding-left: 28px; font-size: 12.5px; }
  ol.set { list-style: square; }
  li { padding: 1px 0; word-break: break-word; }
  .se { margin-bottom: 8px; border: 1px solid var(--border); border-radius: 6px; padding: 4px 8px; }
  .id { font-size: 11px; color: var(--fg-muted); }
  .muted { font-size: 12px; color: var(--fg-muted); }
  .err { margin: 8px; padding: 8px 10px; font-size: 12.5px; color: var(--danger); border: 1px solid color-mix(in srgb, var(--danger) 40%, var(--border)); border-radius: 6px; white-space: pre-wrap; }
</style>
