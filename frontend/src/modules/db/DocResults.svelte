<script lang="ts">
  import JsonNode from './JsonNode.svelte';
  import type { QueryResult } from './client';
  import { copyText, docsToJSONText, downloadText, fmtDuration } from './format';

  let { result }: { result: QueryResult } = $props();

  const PAGE = 50;
  let shown = $state(PAGE);
  let note = $state('');
  let noteTimer: ReturnType<typeof setTimeout> | undefined;

  const docs = $derived(result.docs ?? []);
  const parsed = $derived(
    docs.slice(0, shown).map((d) => {
      try {
        return JSON.parse(d) as unknown;
      } catch {
        return d;
      }
    }),
  );

  function title(d: unknown): string {
    if (d && typeof d === 'object' && '_id' in (d as object)) {
      const id = (d as Record<string, unknown>)._id;
      if (id && typeof id === 'object' && '$oid' in (id as object)) return String((id as Record<string, unknown>).$oid);
      return typeof id === 'string' ? id : JSON.stringify(id);
    }
    return '';
  }

  async function copy() {
    note = (await copyText(docsToJSONText(docs))) ? 'Disalin (JSON)' : 'Gagal menyalin (izin clipboard)';
    clearTimeout(noteTimer);
    noteTimer = setTimeout(() => (note = ''), 2000);
  }
</script>

<div class="dr">
  <div class="bar">
    <span class="stat"><b>{result.rowCount.toLocaleString('id-ID')}</b> dokumen · {fmtDuration(result.durationMs)}</span>
    {#if result.truncated}<span class="trunc" title={result.truncReason}>terpotong</span>{/if}
    <span class="grow"></span>
    {#if note}<span class="note" role="status">{note}</span>{/if}
    <button type="button" onclick={copy}>Salin JSON</button>
    <button type="button" onclick={() => downloadText('hasil.json', 'application/json', docsToJSONText(docs))} title="Unduh JSON">&#8681; JSON</button>
  </div>
  {#if result.truncated && result.truncReason}<div class="tr-note">{result.truncReason}. Persempit filter atau naikkan batas di pengaturan koneksi.</div>{/if}
  <div class="list">
    {#if docs.length === 0}
      <div class="empty">Tidak ada dokumen.</div>
    {/if}
    {#each parsed as d, i (i)}
      <div class="doc">
        <div class="dh"><span class="no">#{i + 1}</span><span class="id">{title(d)}</span></div>
        <JsonNode v={d} open={i < 3} />
      </div>
    {/each}
    {#if docs.length > shown}
      <button type="button" class="more" onclick={() => (shown += PAGE)}>Tampilkan {Math.min(PAGE, docs.length - shown)} dokumen lagi ({docs.length - shown} tersisa)</button>
    {/if}
  </div>
</div>

<style>
  .dr { display: flex; flex-direction: column; min-height: 0; flex: 1; }
  .bar { display: flex; align-items: center; gap: 6px; padding: 4px 8px; border-bottom: 1px solid var(--border); font-size: 12px; flex-wrap: wrap; }
  .bar button { padding: 1px 8px; font-size: 11.5px; }
  .grow { flex: 1; }
  .stat { color: var(--fg-muted); }
  .trunc { font-size: 10.5px; font-weight: 600; padding: 0 6px; border-radius: 3px; color: var(--danger); border: 1px solid var(--danger); }
  .note { font-size: 11.5px; color: var(--ok); }
  .tr-note { padding: 3px 8px; font-size: 11.5px; color: var(--fg-muted); border-bottom: 1px solid var(--border); }
  .list { flex: 1; min-height: 0; overflow: auto; padding: 6px 10px 12px; }
  .empty { padding: 10px 0; color: var(--fg-muted); font-size: 13px; }
  .doc { border: 1px solid var(--border); border-radius: 6px; padding: 6px 10px 6px 14px; margin-bottom: 6px; background: var(--bg-elev); }
  .dh { display: flex; gap: 8px; align-items: baseline; font-size: 11px; color: var(--fg-muted); margin-bottom: 2px; }
  .id { font-family: ui-monospace, Menlo, Consolas, monospace; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .more { margin: 6px 0; }
</style>
