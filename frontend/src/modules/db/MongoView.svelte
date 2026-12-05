<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { browse, cancelQuery, errMsg, newQueryId, runQuery, type DbConn, type MongoQuery, type QueryResult } from './client';
  import type { Target } from './target';
  import { hint } from '../../lib/platform';
  import DbSelect from './DbSelect.svelte';
  import DocResults from './DocResults.svelte';
  import HistoryMenu from './HistoryMenu.svelte';

  let { conn, target }: { conn: DbConn; target: Target; visible?: boolean } = $props();

  // Nilai awal diambil sekali (tab dikunci ke satu koneksi/target lewat {#key} di DbPane).
  const init = untrack(() => ({
    db: target.t === 'collection' ? target.database : target.t === 'query' ? (target.database ?? conn.database ?? '') : (conn.database ?? ''),
    coll: target.t === 'collection' ? target.collection : '',
    limit: String(conn.rowLimit),
  }));
  let database = $state(init.db);
  let collection = $state(init.coll);
  let mode = $state<'find' | 'aggregate'>('find');
  let filter = $state('{}');
  let projection = $state('');
  let sort = $state('');
  let skip = $state('0');
  let pipeline = $state('[\n  { "$match": {} }\n]');
  let limit = $state(init.limit);

  let collections = $state<string[]>([]);
  let running = $state(false);
  let result = $state<QueryResult | null>(null);
  let error = $state<string | null>(null);
  let qid: string | null = null;
  let historyKey = $state(0);

  async function loadCollections() {
    collections = [];
    if (!database) return;
    try {
      const r = await browse(conn.id, { op: 'collections', database });
      collections = r.items.map((i) => i.name);
    } catch {
      /* daftar koleksi opsional; input teks tetap bisa dipakai */
    }
  }

  $effect(() => {
    void database;
    untrack(() => void loadCollections());
  });

  async function run() {
    if (running) return;
    if (!database || !collection.trim()) {
      error = 'Pilih database dan isi nama koleksi.';
      return;
    }
    running = true;
    error = null;
    const id = newQueryId();
    qid = id;
    const mongo: MongoQuery =
      mode === 'find'
        ? { collection: collection.trim(), mode, filter, projection, sort, skip: Number(skip) || 0 }
        : { collection: collection.trim(), mode, pipeline };
    try {
      result = await runQuery({ connectionId: conn.id, database, mongo, limit: Number(limit) || undefined, queryId: id });
    } catch (e) {
      error = errMsg(e);
      result = null;
    } finally {
      running = false;
      qid = null;
      historyKey++;
    }
  }

  function cancel() {
    if (qid) void cancelQuery(qid).catch(() => {});
  }

  function onKey(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
      e.preventDefault();
      void run();
    }
  }

  function fromHistory(text: string, db?: string) {
    try {
      const q = JSON.parse(text) as MongoQuery;
      collection = q.collection ?? '';
      mode = q.mode === 'aggregate' ? 'aggregate' : 'find';
      filter = q.filter ?? '{}';
      projection = q.projection ?? '';
      sort = q.sort ?? '';
      skip = String(q.skip ?? 0);
      pipeline = q.pipeline ?? pipeline;
      if (db) database = db;
    } catch {
      /* entri riwayat bukan query Mongo */
    }
  }

  const histLabel = (text: string) => {
    try {
      const q = JSON.parse(text) as MongoQuery;
      return q.mode === 'aggregate' ? `${q.collection}.aggregate(${q.pipeline ?? ''})` : `${q.collection}.find(${q.filter || '{}'})`;
    } catch {
      return text;
    }
  };

  onMount(() => {
    if (target.t === 'collection') untrack(() => void run());
  });
</script>

<div class="mv">
  <div class="tb">
    <DbSelect {conn} bind:value={database} />
    <label class="f">Koleksi
      <input type="text" list="mongo-colls" bind:value={collection} placeholder="nama koleksi" spellcheck="false" />
      <datalist id="mongo-colls">{#each collections as c (c)}<option value={c}></option>{/each}</datalist>
    </label>
    <span class="seg" role="group" aria-label="Mode">
      <button type="button" class:on={mode === 'find'} onclick={() => (mode = 'find')}>find</button>
      <button type="button" class:on={mode === 'aggregate'} onclick={() => (mode = 'aggregate')}>aggregate</button>
    </span>
    <button type="button" class="run" onclick={run} disabled={running} title={hint('⌘Enter', 'Ctrl+Enter')}>&#9654; Jalankan</button>
    {#if running}<button type="button" class="cancel" onclick={cancel}>Batalkan</button><span class="spin">menjalankan...</span>{/if}
    <span class="grow"></span>
    <label class="f">Batas <input class="n" type="number" min="1" max="10000" bind:value={limit} /></label>
    <HistoryMenu connectionId={conn.id} refreshKey={historyKey} format={histLabel} onpick={(e) => fromHistory(e.text, e.database)} />
  </div>
  <div class="form">
    {#if mode === 'find'}
      <label class="fl">Filter (JSON)
        <textarea bind:value={filter} onkeydown={onKey} rows="3" spellcheck="false" placeholder={'{"status": "active"}'}></textarea>
      </label>
      <div class="two">
        <label class="fl">Projection
          <textarea bind:value={projection} onkeydown={onKey} rows="2" spellcheck="false" placeholder={'{"name": 1}'}></textarea>
        </label>
        <label class="fl">Sort
          <textarea bind:value={sort} onkeydown={onKey} rows="2" spellcheck="false" placeholder={'{"createdAt": -1}'}></textarea>
        </label>
        <label class="fl sk">Skip <input class="n" type="number" min="0" bind:value={skip} /></label>
      </div>
    {:else}
      <label class="fl">Pipeline (array JSON)
        <textarea bind:value={pipeline} onkeydown={onKey} rows="6" spellcheck="false"></textarea>
      </label>
    {/if}
    <p class="hint">Extended JSON didukung, mis. <code>{'{"_id": {"$oid": "..."}}'}</code>. {conn.readOnly ? 'Read-only: $out, $merge, dan operator JavaScript ditolak.' : 'Read-only mati: $out/$merge diizinkan.'}</p>
  </div>
  {#if error}<div class="err" role="alert">{error}</div>{/if}
  {#if result}
    <DocResults {result} />
  {/if}
</div>

<style>
  .mv { display: flex; flex-direction: column; min-height: 0; flex: 1; }
  .tb { display: flex; align-items: center; gap: 8px; padding: 6px 8px; flex-wrap: wrap; border-bottom: 1px solid var(--border); }
  .grow { flex: 1; }
  .f { font-size: 12px; color: var(--fg-muted); display: inline-flex; align-items: center; gap: 6px; }
  .f input { padding: 2px 6px; font-size: 12.5px; }
  .n { width: 70px; }
  .seg { display: inline-flex; }
  .seg button { border-radius: 0; padding: 2px 10px; font-size: 12px; }
  .seg button:first-child { border-radius: 4px 0 0 4px; }
  .seg button:last-child { border-radius: 0 4px 4px 0; margin-left: -1px; }
  .seg button.on { background: color-mix(in srgb, var(--accent) 20%, var(--bg-elev)); border-color: var(--accent); color: var(--accent); }
  .run { background: var(--accent); border-color: var(--accent); color: #fff; padding: 3px 12px; font-size: 12.5px; }
  .run:hover:not(:disabled) { background: color-mix(in srgb, var(--accent) 85%, black); }
  .cancel { padding: 3px 10px; font-size: 12.5px; color: var(--danger); border-color: var(--danger); }
  .spin { font-size: 12px; color: var(--fg-muted); }
  .form { padding: 6px 8px; display: flex; flex-direction: column; gap: 6px; border-bottom: 1px solid var(--border); max-height: 45%; overflow: auto; flex: none; }
  .two { display: flex; gap: 8px; flex-wrap: wrap; }
  .two .fl { flex: 1; min-width: 180px; }
  .fl { display: flex; flex-direction: column; gap: 2px; font-size: 11.5px; color: var(--fg-muted); }
  .fl.sk { flex: none; min-width: 0; width: 90px; }
  textarea { width: 100%; resize: vertical; background: var(--bg); color: var(--fg); border: 1px solid var(--border); border-radius: 4px; padding: 6px 8px; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12.5px; outline: none; }
  textarea:focus { border-color: var(--accent); }
  .hint { margin: 0; font-size: 11.5px; color: var(--fg-muted); }
  .err { margin: 8px; padding: 8px 10px; font-size: 12.5px; color: var(--danger); border: 1px solid color-mix(in srgb, var(--danger) 40%, var(--border)); border-radius: 6px; white-space: pre-wrap; word-break: break-word; }
</style>
