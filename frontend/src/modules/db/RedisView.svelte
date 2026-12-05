<script lang="ts">
  import { untrack } from 'svelte';
  import { cancelQuery, errMsg, newQueryId, runQuery, type DbConn, type QueryResult } from './client';
  import { formatRedisReply, fmtDuration } from './format';
  import type { Target } from './target';
  import { hint } from '../../lib/platform';
  import DbSelect from './DbSelect.svelte';
  import HistoryMenu from './HistoryMenu.svelte';

  let { conn, target }: { conn: DbConn; target: Target; visible?: boolean } = $props();

  interface Entry { command: string; ok: boolean; reply: unknown; error?: string; durationMs: number }

  let db = $state(untrack(() => (target.t === 'query' && target.database ? target.database : conn.database || '0')));
  let text = $state('');
  let running = $state(false);
  let result = $state<QueryResult | null>(null);
  let error = $state<string | null>(null);
  let qid: string | null = null;
  let historyKey = $state(0);

  const entries = $derived<Entry[]>(result && Array.isArray(result.value) ? (result.value as Entry[]) : []);

  async function run() {
    if (running || !text.trim()) return;
    running = true;
    error = null;
    const id = newQueryId();
    qid = id;
    try {
      result = await runQuery({ connectionId: conn.id, database: db, text, queryId: id });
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
</script>

<div class="rv">
  <div class="tb">
    <DbSelect {conn} bind:value={db} label="DB" />
    <button type="button" class="run" onclick={run} disabled={running || !text.trim()} title={hint('⌘Enter', 'Ctrl+Enter')}>&#9654; Jalankan</button>
    {#if running}<button type="button" class="cancel" onclick={cancel}>Batalkan</button><span class="spin">menjalankan...</span>{/if}
    <span class="grow"></span>
    <HistoryMenu connectionId={conn.id} refreshKey={historyKey} onpick={(e) => (text = e.text)} />
  </div>
  <textarea
    class="ed"
    bind:value={text}
    onkeydown={onKey}
    rows="4"
    spellcheck="false"
    autocomplete="off"
    placeholder={`Satu perintah per baris, mis. SCAN 0 COUNT 20 (${hint('⌘', 'Ctrl')}+Enter)`}
    aria-label="Konsol perintah Redis"
  ></textarea>
  {#if error}<div class="err" role="alert">{error}</div>{/if}
  {#if result}
    <div class="out">
      {#each entries as e, i (i)}
        <div class="ent">
          <div class="cmd">&gt; {e.command}<span class="ms">{fmtDuration(e.durationMs)}</span></div>
          {#if e.error}
            <pre class="rep bad">(error) {e.error}</pre>
          {:else}
            <pre class="rep">{formatRedisReply(e.reply)}</pre>
          {/if}
        </div>
      {/each}
      {#if result.truncated}<div class="tr">{result.truncReason}</div>{/if}
    </div>
  {:else if !error && !running}
    <div class="hintx">{conn.readOnly ? 'Read-only: perintah tulis ditolak.' : 'Perhatian: koneksi ini bisa menulis.'} SELECT/MULTI/SUBSCRIBE tidak didukung; pilih DB di kiri atas.</div>
  {/if}
</div>

<style>
  .rv { display: flex; flex-direction: column; min-height: 0; flex: 1; }
  .tb { display: flex; align-items: center; gap: 8px; padding: 6px 8px; flex-wrap: wrap; border-bottom: 1px solid var(--border); }
  .grow { flex: 1; }
  .run { background: var(--accent); border-color: var(--accent); color: #fff; padding: 3px 12px; font-size: 12.5px; }
  .run:hover:not(:disabled) { background: color-mix(in srgb, var(--accent) 85%, black); }
  .cancel { padding: 3px 10px; font-size: 12.5px; color: var(--danger); border-color: var(--danger); }
  .spin { font-size: 12px; color: var(--fg-muted); }
  .ed { flex: none; width: 100%; min-height: 60px; resize: vertical; border: 0; border-bottom: 1px solid var(--border); background: var(--bg); color: var(--fg); padding: 8px 10px; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; outline: none; }
  .out { flex: 1; min-height: 0; overflow: auto; padding: 8px 10px; }
  .ent { margin-bottom: 8px; }
  .cmd { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 12.5px; color: var(--accent); display: flex; gap: 10px; }
  .ms { color: var(--fg-muted); font-size: 11px; }
  .rep { margin: 2px 0 0; font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 12.5px; white-space: pre-wrap; word-break: break-word; }
  .rep.bad { color: var(--danger); }
  .tr { font-size: 12px; color: var(--danger); }
  .err { margin: 8px; padding: 8px 10px; font-size: 12.5px; color: var(--danger); border: 1px solid color-mix(in srgb, var(--danger) 40%, var(--border)); border-radius: 6px; white-space: pre-wrap; word-break: break-word; }
  .hintx { padding: 12px; font-size: 12.5px; color: var(--fg-muted); }
</style>
