<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { cancelQuery, errMsg, newQueryId, runQuery, type DbConn, type QueryResult, type SqlKind } from './client';
  import { selectAll, type Target } from './target';
  import { hint } from '../../lib/platform';
  import DbSelect from './DbSelect.svelte';
  import ResultTable from './ResultTable.svelte';
  import HistoryMenu from './HistoryMenu.svelte';

  let { conn, target, visible }: { conn: DbConn; target: Target; visible: boolean } = $props();

  // Tab dikunci ke satu koneksi/target (DbPane me-remount lewat {#key}); nilai awal sengaja diambil sekali.
  const init = untrack(() => {
    // Oracle: conn.database adalah service name, bukan schema; jangan dipakai sebagai pilihan awal.
    const fallback = conn.kind === 'oracle' ? '' : (conn.database ?? '');
    const db = target.t === 'table' ? (target.database ?? '') : target.t === 'query' ? (target.database ?? fallback) : fallback;
    return { kind: conn.kind as SqlKind, db, limit: String(conn.rowLimit) };
  });
  const sqlKind = init.kind;

  let database = $state(init.db);
  let text = $state('');
  let limit = $state(init.limit);
  let running = $state(false);
  let result = $state<QueryResult | null>(null);
  let error = $state<string | null>(null);
  let qid: string | null = null;
  let historyKey = $state(0);

  async function run() {
    if (running || !text.trim()) return;
    running = true;
    error = null;
    const id = newQueryId();
    qid = id;
    try {
      result = await runQuery({ connectionId: conn.id, database: database || undefined, text, limit: Number(limit) || undefined, queryId: id });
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

  onMount(() => {
    if (target.t === 'table') {
      text = selectAll(sqlKind, target.schema, target.table, Math.min(Number(limit) || 500, 500));
      untrack(() => void run());
    }
  });
</script>

<div class="sv">
  <div class="tb">
    {#if conn.kind !== 'sqlite'}<DbSelect {conn} bind:value={database} label={conn.kind === 'oracle' ? 'Schema' : 'Database'} />{/if}
    <button type="button" class="run" onclick={run} disabled={running || !text.trim()} title={hint('⌘Enter', 'Ctrl+Enter')}>&#9654; Jalankan</button>
    {#if running}<button type="button" class="cancel" onclick={cancel}>Batalkan</button><span class="spin">menjalankan...</span>{/if}
    <span class="grow"></span>
    <label class="lim" title="Batas baris hasil untuk eksekusi ini">Batas <input type="number" min="1" max="10000" bind:value={limit} /></label>
    <HistoryMenu connectionId={conn.id} refreshKey={historyKey} onpick={(e) => { text = e.text; if (e.database) database = e.database; }} />
  </div>
  <textarea
    class="ed"
    bind:value={text}
    onkeydown={onKey}
    spellcheck="false"
    autocomplete="off"
    rows="6"
    placeholder={`SELECT * FROM ... (${hint('⌘', 'Ctrl')}+Enter untuk menjalankan)`}
    aria-label="Editor query SQL"
  ></textarea>
  {#if error}<div class="err" role="alert">{error}</div>{/if}
  {#if result}
    {#if result.kind === 'status'}
      <div class="status" role="status">{result.message ?? 'OK'} · {result.durationMs} ms</div>
    {:else}
      <ResultTable {result} />
    {/if}
  {:else if !error && !running}
    <div class="hint">Hasil tampil di sini. {conn.readOnly ? 'Koneksi ini read-only: hanya SELECT/WITH/SHOW/EXPLAIN.' : 'Perhatian: koneksi ini bisa menulis.'}</div>
  {/if}
</div>

<style>
  .sv { display: flex; flex-direction: column; min-height: 0; flex: 1; }
  .tb { display: flex; align-items: center; gap: 8px; padding: 6px 8px; flex-wrap: wrap; border-bottom: 1px solid var(--border); }
  .grow { flex: 1; }
  .run { background: var(--accent); border-color: var(--accent); color: #fff; padding: 3px 12px; font-size: 12.5px; }
  .run:hover:not(:disabled) { background: color-mix(in srgb, var(--accent) 85%, black); }
  .cancel { padding: 3px 10px; font-size: 12.5px; color: var(--danger); border-color: var(--danger); }
  .spin { font-size: 12px; color: var(--fg-muted); }
  .lim { font-size: 12px; color: var(--fg-muted); display: inline-flex; gap: 4px; align-items: center; }
  .lim input { width: 70px; padding: 2px 6px; font-size: 12px; }
  .tb button { padding: 3px 10px; font-size: 12.5px; }
  .ed { flex: none; width: 100%; min-height: 80px; max-height: 50%; resize: vertical; border: 0; border-bottom: 1px solid var(--border); background: var(--bg); color: var(--fg); padding: 8px 10px; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; line-height: 1.45; outline: none; tab-size: 2; }
  .err { margin: 8px; padding: 8px 10px; font-size: 12.5px; color: var(--danger); border: 1px solid color-mix(in srgb, var(--danger) 40%, var(--border)); border-radius: 6px; white-space: pre-wrap; word-break: break-word; }
  .status { margin: 8px; padding: 8px 10px; font-size: 13px; color: var(--ok); }
  .hint { padding: 12px; font-size: 12.5px; color: var(--fg-muted); }
</style>
