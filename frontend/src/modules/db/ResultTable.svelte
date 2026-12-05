<script lang="ts">
  import type { QueryResult } from './client';
  import { copyText, downloadText, fmtDuration, isNumericType, toCSV, toJSONText, toTSV } from './format';

  let { result }: { result: QueryResult } = $props();

  const ROW_H = 24;
  const OVERSCAN = 12;

  let viewport = $state<HTMLDivElement | undefined>();
  let scrollTop = $state(0);
  let height = $state(300);
  let note = $state('');
  let noteTimer: ReturnType<typeof setTimeout> | undefined;

  const cols = $derived(result.columns ?? []);
  const rows = $derived(result.rows ?? []);

  // Lebar kolom dari nama dan contoh 100 baris pertama.
  const widths = $derived(
    cols.map((c, i) => {
      let max = c.name.length;
      const n = Math.min(rows.length, 100);
      for (let r = 0; r < n; r++) {
        const v = rows[r][i];
        const len = v === null ? 4 : String(v).length;
        if (len > max) max = len;
      }
      return Math.max(70, Math.min(360, max * 7.5 + 24));
    }),
  );
  const totalW = $derived(widths.reduce((a, b) => a + b, 0));

  const start = $derived(Math.max(0, Math.floor(scrollTop / ROW_H) - OVERSCAN));
  const end = $derived(Math.min(rows.length, Math.ceil((scrollTop + height) / ROW_H) + OVERSCAN));
  const visible = $derived(rows.slice(start, end));
  const numeric = $derived(cols.map((c) => isNumericType(c.type)));

  function flash(msg: string) {
    note = msg;
    clearTimeout(noteTimer);
    noteTimer = setTimeout(() => (note = ''), 2000);
  }
  async function copy(kind: 'csv' | 'json' | 'tsv') {
    const text = kind === 'csv' ? toCSV(result) : kind === 'json' ? toJSONText(result) : toTSV(result);
    flash((await copyText(text)) ? `Disalin (${kind.toUpperCase()})` : 'Gagal menyalin (izin clipboard)');
  }
  function save(kind: 'csv' | 'json') {
    if (kind === 'csv') downloadText('hasil.csv', 'text/csv;charset=utf-8', toCSV(result));
    else downloadText('hasil.json', 'application/json', toJSONText(result));
  }
</script>

<div class="rt">
  <div class="bar">
    <span class="stat">
      <b>{result.rowCount.toLocaleString('id-ID')}</b> baris · {cols.length} kolom · {fmtDuration(result.durationMs)}
    </span>
    {#if result.truncated}<span class="trunc" title={result.truncReason}>terpotong</span>{/if}
    <span class="grow"></span>
    {#if note}<span class="note" role="status">{note}</span>{/if}
    <button type="button" onclick={() => copy('tsv')} title="Salin sebagai TSV (tempel ke spreadsheet)">Salin</button>
    <button type="button" onclick={() => copy('csv')}>CSV</button>
    <button type="button" onclick={() => copy('json')}>JSON</button>
    <button type="button" onclick={() => save('csv')} title="Unduh CSV">&#8681; CSV</button>
    <button type="button" onclick={() => save('json')} title="Unduh JSON">&#8681; JSON</button>
  </div>
  {#if result.truncated && result.truncReason}<div class="tr-note">{result.truncReason}. Persempit query atau naikkan batas baris di pengaturan koneksi.</div>{/if}
  {#if rows.length === 0}
    <div class="empty">Tidak ada baris.</div>
  {:else}
    <div class="vp" bind:this={viewport} bind:clientHeight={height} onscroll={() => (scrollTop = viewport?.scrollTop ?? 0)}>
      <table style:width={`${totalW + 56}px`}>
        <colgroup>
          <col style="width:56px" />
          {#each widths as w, i (i)}<col style:width={`${w}px`} />{/each}
        </colgroup>
        <thead>
          <tr>
            <th class="idx">#</th>
            {#each cols as c, i (i)}
              <th title={c.type ? `${c.name} (${c.type})` : c.name}>
                <span class="cn">{c.name}</span>{#if c.type}<span class="ct">{c.type}</span>{/if}
              </th>
            {/each}
          </tr>
        </thead>
        <tbody>
          {#if start > 0}<tr class="sp" style:height={`${start * ROW_H}px`}><td colspan={cols.length + 1}></td></tr>{/if}
          {#each visible as row, ri (start + ri)}
            <tr style:height={`${ROW_H}px`}>
              <td class="idx">{start + ri + 1}</td>
              {#each row as cell, ci (ci)}
                {#if cell === null}
                  <td class="null" title="NULL">NULL</td>
                {:else if cell === ''}
                  <td class="empty-s" title="string kosong">''</td>
                {:else}
                  <td class:num={numeric[ci] || typeof cell === 'number'} title={String(cell).length > 40 ? String(cell) : undefined}>{String(cell)}</td>
                {/if}
              {/each}
            </tr>
          {/each}
          {#if end < rows.length}<tr class="sp" style:height={`${(rows.length - end) * ROW_H}px`}><td colspan={cols.length + 1}></td></tr>{/if}
        </tbody>
      </table>
    </div>
  {/if}
</div>

<style>
  .rt { display: flex; flex-direction: column; min-height: 0; flex: 1; }
  .bar { display: flex; align-items: center; gap: 6px; padding: 4px 8px; border-bottom: 1px solid var(--border); font-size: 12px; flex-wrap: wrap; }
  .bar button { padding: 1px 8px; font-size: 11.5px; }
  .grow { flex: 1; }
  .stat { color: var(--fg-muted); }
  .trunc { font-size: 10.5px; font-weight: 600; padding: 0 6px; border-radius: 3px; color: var(--danger); border: 1px solid var(--danger); }
  .note { font-size: 11.5px; color: var(--ok); }
  .tr-note { padding: 3px 8px; font-size: 11.5px; color: var(--fg-muted); border-bottom: 1px solid var(--border); }
  .empty { padding: 16px; color: var(--fg-muted); font-size: 13px; }
  .vp { flex: 1; min-height: 0; overflow: auto; }
  table { table-layout: fixed; border-collapse: collapse; font-size: 12.5px; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
  th { position: sticky; top: 0; z-index: 1; height: 26px; text-align: left; padding: 0 8px; background: var(--bg-elev); border-bottom: 1px solid var(--border); border-right: 1px solid var(--border); font-weight: 600; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .cn { margin-right: 6px; }
  .ct { font-weight: 400; font-size: 10.5px; color: var(--fg-muted); }
  td { padding: 0 8px; border-bottom: 1px solid color-mix(in srgb, var(--border) 60%, transparent); border-right: 1px solid color-mix(in srgb, var(--border) 40%, transparent); overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  td.num { text-align: right; }
  td.null, td.empty-s { color: var(--fg-muted); font-style: italic; }
  td.null { opacity: 0.8; }
  .idx { width: 56px; text-align: right; color: var(--fg-muted); font-size: 11px; background: var(--bg-elev); }
  tr:hover td:not(.idx) { background: var(--bg-hover); }
  tr.sp td { padding: 0; border: 0; }
</style>
