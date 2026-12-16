<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { cancelQuery, errMsg, newQueryId, runQuery, splitSql, type DbConn, type QueryResult, type SqlKind } from './client';
  import { selectAll, type Target } from './target';
  import { hint } from '../../lib/platform';
  import DbSelect from './DbSelect.svelte';
  import ResultTable from './ResultTable.svelte';
  import HistoryMenu from './HistoryMenu.svelte';
  import SqlEditor from './SqlEditor.svelte';
  import { SchemaCache } from './completion';

  let { conn, target, visible, tabId }: { conn: DbConn; target: Target; visible: boolean; tabId?: string } = $props();

  // Tab dikunci ke satu koneksi/target (DbPane me-remount lewat {#key}); nilai awal sengaja diambil sekali.
  const init = untrack(() => {
    // Oracle: conn.database adalah service name, bukan schema; jangan dipakai sebagai pilihan awal.
    const fallback = conn.kind === 'oracle' ? '' : (conn.database ?? '');
    const db = target.t === 'table' ? (target.database ?? '') : target.t === 'query' ? (target.database ?? fallback) : fallback;
    return { kind: conn.kind as SqlKind, db, limit: String(conn.rowLimit) };
  });
  const sqlKind = init.kind;

  // Daftar tabel/kolom untuk autocomplete; dimuat di latar belakang dan ikut pilihan database.
  const schema = untrack(() => new SchemaCache(conn, init.db));

  /** Hasil satu pernyataan dalam satu eksekusi (skrip bisa berisi beberapa pernyataan). */
  interface StmtResult { sql: string; result?: QueryResult; error?: string }

  let database = $state(init.db);
  // Draft editor disimpan per tab agar tidak hilang saat pindah workspace / tab di-remount.
  const draftKey = untrack(() => (tabId ? 'shikigami.db.draft.' + tabId : ''));
  const baseline = untrack(() =>
    target.t === 'table'
      ? selectAll(sqlKind, target.schema, target.table, Math.min(Number(init.limit) || 500, 500))
      : target.t === 'query' && target.sql
        ? target.sql
        : '',
  );
  const draft = (() => {
    try { return draftKey ? localStorage.getItem(draftKey) : null; } catch { return null; }
  })();
  let text = $state(draft ?? baseline);

  $effect(() => {
    const v = text;
    if (!draftKey) return;
    try {
      if (v === baseline) localStorage.removeItem(draftKey);
      else localStorage.setItem(draftKey, v);
    } catch { /* abaikan */ }
  });
  let limit = $state(init.limit);
  let running = $state(false);
  let results = $state<StmtResult[]>([]);
  let active = $state(0);
  let topError = $state<string | null>(null);
  let progress = $state<{ n: number; total: number } | null>(null);
  let hasSelection = $state(false);
  let editor = $state<ReturnType<typeof SqlEditor> | undefined>();
  let qid: string | null = null;
  let aborted = false;
  let historyKey = $state(0);

  const cur = $derived(results[active]);

  async function run() {
    if (running) return;
    // Ada seleksi: jalankan seleksi saja; tidak ada: jalankan seluruh isi editor.
    const sel = editor?.selectedText() ?? '';
    const src = sel.trim() ? sel : text;
    if (!src.trim()) return;
    running = true;
    topError = null;
    results = [];
    active = 0;
    aborted = false;
    progress = null;
    try {
      let stmts: string[];
      try {
        stmts = await splitSql(conn.id, src);
      } catch (e) {
        topError = errMsg(e);
        return;
      }
      if (!stmts.length) {
        topError = 'Tidak ada pernyataan SQL untuk dijalankan.';
        return;
      }
      for (let i = 0; i < stmts.length; i++) {
        if (aborted) break;
        progress = { n: i + 1, total: stmts.length };
        const id = newQueryId();
        qid = id;
        const entry: StmtResult = { sql: stmts[i] };
        try {
          entry.result = await runQuery({ connectionId: conn.id, database: database || undefined, text: stmts[i], limit: Number(limit) || undefined, queryId: id });
        } catch (e) {
          entry.error = errMsg(e);
        }
        results = [...results, entry];
        active = results.length - 1;
        if (entry.error) break; // berhenti di galat pertama; pernyataan berikutnya tidak dijalankan
      }
    } finally {
      running = false;
      qid = null;
      progress = null;
      historyKey++;
    }
  }

  function cancel() {
    aborted = true;
    if (qid) void cancelQuery(qid).catch(() => {});
  }

  const okCount = $derived(results.filter((r) => !r.error).length);
  const preview = (s: string) => s.replace(/\s+/g, ' ').trim().slice(0, 80);

  function onDatabase(v: string) {
    schema.setDatabase(v);
  }

  onMount(() => {
    void schema.load();
    // Ada draft hasil editan: tampilkan apa adanya, jangan dijalankan otomatis (bisa berisi query tulis).
    if (draft !== null) return;
    if (target.t === 'table') {
      untrack(() => void run());
    } else if (target.t === 'query' && target.sql && target.autorun) {
      untrack(() => void run());
    }
  });
</script>

<div class="sv">
  <div class="tb">
    {#if conn.kind !== 'sqlite'}<DbSelect {conn} bind:value={database} onchange={onDatabase} label={conn.kind === 'oracle' ? 'Schema' : 'Database'} />{/if}
    <button type="button" class="run" onclick={run} disabled={running || !text.trim()} title={hint('⌘Enter', 'Ctrl+Enter') + (hasSelection ? ': jalankan teks yang dipilih' : ': jalankan seluruh isi editor (pilih teks untuk menjalankan sebagian)')}>
      &#9654; {hasSelection ? 'Jalankan pilihan' : 'Jalankan semua'}
    </button>
    {#if running}
      <button type="button" class="cancel" onclick={cancel}>Batalkan</button>
      <span class="spin">menjalankan{progress && progress.total > 1 ? ` ${progress.n}/${progress.total}` : ''}...</span>
    {/if}
    <span class="grow"></span>
    <label class="lim" title="Batas baris hasil untuk tiap pernyataan">Batas <input type="number" min="1" max="10000" bind:value={limit} /></label>
    <HistoryMenu connectionId={conn.id} refreshKey={historyKey} onpick={(e) => { text = e.text; if (e.database) { database = e.database; onDatabase(e.database); } }} />
  </div>
  <div class="edwrap">
    <SqlEditor
      bind:this={editor}
      bind:value={text}
      kind={conn.kind}
      {schema}
      onrun={run}
      onselection={(s) => (hasSelection = s)}
      placeholder={`SELECT * FROM ... (${hint('⌘', 'Ctrl')}+Enter menjalankan pilihan atau semua; ketik "sel", "ins", "join" untuk snippet)`}
    />
  </div>

  {#if topError}<div class="err" role="alert">{topError}</div>{/if}
  {#if results.length > 1 || (results.length === 1 && progress)}
    <div class="tabs" role="tablist" aria-label="Hasil per pernyataan">
      {#each results as r, i (i)}
        <button type="button" role="tab" aria-selected={i === active} class="rt" class:on={i === active} class:bad={!!r.error} title={r.sql} onclick={() => (active = i)}>
          <span class="n">{i + 1}</span>{preview(r.sql)}
        </button>
      {/each}
      <span class="sum">{okCount}/{results.length} selesai{results.at(-1)?.error ? ', berhenti di galat' : ''}</span>
    </div>
  {/if}
  {#if cur}
    {#if cur.error}
      <div class="err" role="alert">{results.length > 1 ? `Pernyataan ${active + 1}: ` : ''}{cur.error}</div>
    {:else if cur.result}
      {#if cur.result.kind === 'status'}
        <div class="status" role="status">{cur.result.message ?? 'OK'} · {cur.result.durationMs} ms</div>
      {:else}
        <ResultTable result={cur.result} />
      {/if}
    {/if}
  {:else if !topError && !running}
    <div class="hint">Hasil tampil di sini. {conn.readOnly ? 'Koneksi ini read-only: hanya perintah baca yang diizinkan.' : 'Perhatian: koneksi ini bisa menulis.'} Beberapa pernyataan dipisah <code>;</code> dijalankan berurutan.</div>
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
  .edwrap { flex: none; height: 170px; min-height: 80px; max-height: 60%; resize: vertical; overflow: hidden; border-bottom: 1px solid var(--border); }
  .tabs { flex: none; display: flex; align-items: center; gap: 2px; padding: 4px 8px 0; overflow-x: auto; border-bottom: 1px solid var(--border); }
  .rt { flex: none; max-width: 240px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12px; padding: 3px 8px; border: 1px solid transparent; border-bottom: 0; border-radius: 5px 5px 0 0; background: transparent; color: var(--fg-muted); }
  .rt:hover:not(:disabled) { background: var(--bg-hover); }
  .rt.on { color: var(--fg); background: var(--bg-elev); border-color: var(--border); }
  .rt.bad { color: var(--danger); }
  .rt .n { display: inline-block; min-width: 14px; margin-right: 6px; font-weight: 700; }
  .sum { margin-left: auto; padding: 0 4px 4px 12px; flex: none; font-size: 11.5px; color: var(--fg-muted); }
  .err { margin: 8px; padding: 8px 10px; font-size: 12.5px; color: var(--danger); border: 1px solid color-mix(in srgb, var(--danger) 40%, var(--border)); border-radius: 6px; white-space: pre-wrap; word-break: break-word; }
  .status { margin: 8px; padding: 8px 10px; font-size: 13px; color: var(--ok); }
  .hint { padding: 12px; font-size: 12.5px; color: var(--fg-muted); }
  .hint code { font-family: ui-monospace, monospace; }
</style>
