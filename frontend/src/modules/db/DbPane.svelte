<script lang="ts">
  import type { Tab } from '../layout/model';
  import { connections, startConnections } from './store';
  import { KIND_LABEL, isSqlKind } from './client';
  import { decodeTarget } from './target';
  import SqlView from './SqlView.svelte';
  import MongoView from './MongoView.svelte';
  import RedisView from './RedisView.svelte';
  import RedisKeyView from './RedisKeyView.svelte';

  let { pane, visible }: { pane: Tab; paneId?: string; visible: boolean } = $props();

  startConnections();

  const target = $derived(decodeTarget(pane.viewId));
  const conn = $derived($connections.find((c) => c.id === pane.sourceId));
</script>

<div class="dbp" class:hidden={!visible}>
  {#if !conn}
    <div class="gone">
      {#if $connections.length === 0}Memuat koneksi...{:else}Koneksi tidak ditemukan (mungkin sudah dihapus). Tutup tab ini dan buka dari panel Database.{/if}
    </div>
  {:else}
    <div class="hdr">
      <span class="kind" data-kind={conn.kind}>{KIND_LABEL[conn.kind]}</span>
      <span class="cn" title={conn.name}>{conn.name}</span>
      {#if conn.readOnly}
        <span class="ro" title="Hanya perintah baca yang diizinkan">READ-ONLY</span>
      {:else}
        <span class="rw" title="Read-only dimatikan: query tulis dijalankan sungguhan">BISA MENULIS</span>
      {/if}
      <span class="lim">batas {conn.rowLimit} baris · timeout {conn.timeoutSec} dtk</span>
    </div>
    {#key conn.id + pane.viewId}
      {#if isSqlKind(conn.kind)}
        <SqlView {conn} {target} {visible} tabId={pane.id} />
      {:else if conn.kind === 'mongodb'}
        <MongoView {conn} {target} {visible} />
      {:else if target.t === 'key'}
        <RedisKeyView {conn} db={target.db} keyName={target.key} />
      {:else}
        <RedisView {conn} {target} {visible} />
      {/if}
    {/key}
  {/if}
</div>

<style>
  .dbp { display: flex; flex-direction: column; height: 100%; min-height: 0; min-width: 0; background: var(--bg); color: var(--fg); }
  .dbp.hidden { display: none; }
  .gone { padding: 24px; color: var(--fg-muted); font-size: 13px; }
  .hdr { flex: none; display: flex; align-items: center; gap: 8px; padding: 5px 10px; border-bottom: 1px solid var(--border); background: var(--bg-elev); font-size: 12px; flex-wrap: wrap; }
  .kind { font-size: 10.5px; font-weight: 700; padding: 0 6px; line-height: 16px; border-radius: 3px; color: #fff; background: var(--fg-muted); }
  .kind[data-kind='postgres'] { background: #336791; }
  .kind[data-kind='mysql'] { background: #00758f; }
  .kind[data-kind='sqlserver'] { background: #a4373a; }
  .kind[data-kind='mariadb'] { background: #1f6f8b; }
  .kind[data-kind='tidb'] { background: #dc150b; }
  .kind[data-kind='cockroachdb'] { background: #6933ff; }
  .kind[data-kind='sqlite'] { background: #3b7aa8; }
  .kind[data-kind='oracle'] { background: #c74634; }
  .kind[data-kind='mongodb'] { background: #3f8f4e; }
  .kind[data-kind='redis'] { background: #c0392b; }
  .cn { font-weight: 600; max-width: 40%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ro { font-size: 10px; font-weight: 700; padding: 0 6px; line-height: 16px; border-radius: 3px; color: var(--ok); border: 1px solid var(--ok); }
  .rw { font-size: 10px; font-weight: 700; padding: 0 6px; line-height: 16px; border-radius: 3px; color: var(--danger); border: 1px solid var(--danger); }
  .lim { margin-left: auto; color: var(--fg-muted); font-size: 11px; }
</style>
