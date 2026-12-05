<script lang="ts">
  import { untrack, tick } from 'svelte';
  import { onEvent } from '../../lib/ipc';
  import {
    followLogs, keepaliveLogs, stopLogs, snapshotLogs, parseLogLine, randomStreamId, parseDockerError,
    type DockerError,
  } from './client';
  import ErrorBox from './ErrorBox.svelte';

  let { id, active, running }: { id: string; active: boolean; running: boolean } = $props();

  const MAX_LINES = 5000;
  const TAILS = [100, 500, 1000, 5000];

  type Entry = { n: number; ts: string; text: string };
  let lines = $state<Entry[]>([]);
  let seqNo = 0;
  let follow = $state(untrack(() => running));
  let tail = $state(500);
  let showTs = $state(false);
  let autoScroll = $state(true);
  let query = $state('');
  let loading = $state(false);
  let ended = $state('');
  let err = $state<DockerError | null>(null);
  let copied = $state(false);
  let box = $state<HTMLDivElement | null>(null);

  let pending: Entry[] = [];
  let flushTimer: ReturnType<typeof setTimeout> | null = null;

  function push(raw: string[]) {
    for (const r of raw) {
      const p = parseLogLine(r);
      pending.push({ n: seqNo++, ts: p.ts, text: p.text });
    }
    if (flushTimer === null) flushTimer = setTimeout(flush, 80);
  }
  function flush() {
    flushTimer = null;
    if (pending.length === 0) return;
    const next = lines.concat(pending);
    pending = [];
    lines = next.length > MAX_LINES ? next.slice(next.length - MAX_LINES) : next;
    if (autoScroll) void scrollEnd();
  }
  async function scrollEnd() {
    await tick();
    if (box) box.scrollTop = box.scrollHeight;
  }
  function onScroll() {
    if (!box) return;
    const atEnd = box.scrollHeight - box.scrollTop - box.clientHeight < 24;
    if (atEnd !== autoScroll) autoScroll = atEnd;
  }
  function reset() {
    lines = [];
    pending = [];
    if (flushTimer !== null) { clearTimeout(flushTimer); flushTimer = null; }
    ended = '';
    err = null;
  }

  // Satu "sesi" log per kombinasi (id, follow, tail, reload) selama pane terlihat.
  // Saat pane tersembunyi atau komponen dilepas, stream dihentikan di daemon (tidak bocor).
  let reloadKey = $state(0);
  $effect(() => {
    const cid = id, fol = follow, tl = tail;
    void reloadKey;
    if (!active) return;
    return untrack(() => start(cid, fol, tl));
  });

  function start(cid: string, fol: boolean, tl: number): () => void {
    reset();
    loading = true;
    autoScroll = true;
    let dead = false;
    let sid = '';
    let unsub: (() => void) | null = null;
    let ka: ReturnType<typeof setInterval> | null = null;

    if (!fol) {
      snapshotLogs(cid, tl)
        .then((l) => { if (!dead) { push(l); loading = false; } })
        .catch((e) => { if (!dead) { err = parseDockerError(e); loading = false; } });
      return () => { dead = true; };
    }
    sid = randomStreamId();
    // Berlangganan dulu agar baris awal tidak terlewat, baru minta daemon memulai stream.
    unsub = onEvent('docker.log.' + sid, (_t, payload) => {
      if (dead) return;
      const ev = payload as { lines?: string[]; end?: boolean; error?: DockerError } | null;
      if (!ev) return;
      if (ev.lines?.length) { loading = false; push(ev.lines); }
      if (ev.end) {
        loading = false;
        ended = ev.error ? ev.error.message : 'Stream log berakhir (container berhenti atau dihapus).';
        if (ev.error && lines.length === 0 && pending.length === 0) err = ev.error;
      }
    });
    followLogs(sid, cid, tl)
      .then(() => {
        if (dead) return;
        // Jika container tidak menghasilkan log sama sekali, jangan menggantung di "memuat".
        setTimeout(() => { if (!dead) loading = false; }, 1500);
      })
      .catch((e) => { if (!dead) { err = parseDockerError(e); loading = false; } });
    ka = setInterval(() => { void keepaliveLogs(sid).catch(() => {}); }, 20000);
    return () => {
      dead = true;
      if (ka) clearInterval(ka);
      unsub?.();
      void stopLogs(sid).catch(() => {});
    };
  }

  let needle = $derived(query.trim().toLowerCase());
  let shown = $derived(needle ? lines.filter((l) => l.text.toLowerCase().includes(needle)) : lines);

  function segments(text: string): { t: string; hit: boolean }[] {
    if (!needle) return [{ t: text, hit: false }];
    const out: { t: string; hit: boolean }[] = [];
    const low = text.toLowerCase();
    let i = 0;
    while (i < text.length) {
      const j = low.indexOf(needle, i);
      if (j < 0) { out.push({ t: text.slice(i), hit: false }); break; }
      if (j > i) out.push({ t: text.slice(i, j), hit: false });
      out.push({ t: text.slice(j, j + needle.length), hit: true });
      i = j + needle.length;
    }
    return out;
  }

  async function copy() {
    const txt = shown.map((l) => (showTs && l.ts ? l.ts + ' ' : '') + l.text).join('\n');
    try {
      await navigator.clipboard.writeText(txt);
      copied = true;
      setTimeout(() => { copied = false; }, 1500);
    } catch { /* clipboard tidak tersedia */ }
  }
  function clear() {
    lines = [];
    pending = [];
  }
</script>

<div class="logs">
  <div class="bar">
    <label class="chk"><input type="checkbox" bind:checked={follow} /> Follow</label>
    <label class="chk"><input type="checkbox" bind:checked={showTs} /> Timestamp</label>
    <label class="chk">Baris
      <select bind:value={tail} aria-label="Jumlah baris terakhir">
        {#each TAILS as n (n)}<option value={n}>{n}</option>{/each}
      </select>
    </label>
    <input class="q" type="search" placeholder="Cari di log" aria-label="Cari di log" bind:value={query} />
    <span class="grow"></span>
    <button type="button" class:on={autoScroll} aria-pressed={autoScroll} title="Gulir otomatis ke bawah"
      onclick={() => { autoScroll = !autoScroll; if (autoScroll) void scrollEnd(); }}>Auto-scroll</button>
    <button type="button" onclick={copy}>{copied ? 'Tersalin' : 'Salin'}</button>
    <button type="button" onclick={clear}>Bersihkan</button>
    <button type="button" onclick={() => reloadKey++}>Muat ulang</button>
  </div>
  {#if err}
    <ErrorBox error={err} onretry={() => reloadKey++} />
  {/if}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="out" bind:this={box} onscroll={onScroll} role="log" aria-live="off" tabindex="0">
    {#if loading && lines.length === 0}
      <div class="note">Memuat log...</div>
    {:else if !err && lines.length === 0 && !ended}
      <div class="note">Belum ada log.</div>
    {/if}
    {#each shown as l (l.n)}
      <div class="ln">{#if showTs && l.ts}<span class="ts">{l.ts}</span> {/if}{#each segments(l.text) as s, i (i)}{#if s.hit}<mark>{s.t}</mark>{:else}{s.t}{/if}{/each}</div>
    {/each}
    {#if ended}<div class="note">{ended}</div>{/if}
  </div>
  <div class="foot">
    {shown.length}{needle ? ` / ${lines.length}` : ''} baris{lines.length >= MAX_LINES ? ` (maks ${MAX_LINES}, yang lama dibuang)` : ''}
    {#if follow && !ended && !err} · live{/if}
  </div>
</div>

<style>
  .logs { display: flex; flex-direction: column; flex: 1; min-height: 0; min-width: 0; }
  .bar {
    flex: none; display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; padding: 6px 12px;
    border-bottom: 1px solid var(--border, #333); font-size: 12.5px;
  }
  .grow { flex: 1; }
  .chk { display: inline-flex; align-items: center; gap: 4px; color: var(--fg-muted, #888); cursor: pointer; }
  .bar button, select {
    background: var(--bg-elev, #222); color: var(--fg, #ddd); border: 1px solid var(--border, #333);
    border-radius: 4px; padding: 2px 8px; font-size: 12.5px; cursor: pointer;
  }
  .bar button:hover { background: var(--bg-hover, #2c2c2c); }
  .bar button.on { border-color: var(--accent, #6aa8e8); }
  .bar :global(:focus-visible) { outline: 2px solid var(--accent, #6aa8e8); outline-offset: 1px; }
  .q {
    min-width: 120px; flex: 1 1 140px; max-width: 260px; box-sizing: border-box; padding: 3px 8px; font-size: 12.5px;
    color: var(--fg, #ddd); background: var(--bg-elev, #222); border: 1px solid var(--border, #333); border-radius: 4px;
  }
  .out {
    flex: 1; min-height: 0; overflow: auto; padding: 6px 12px; background: var(--bg, #181818);
    font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 12px; line-height: 1.45;
  }
  .ln { white-space: pre-wrap; overflow-wrap: anywhere; color: var(--fg, #ddd); }
  .ts { color: var(--fg-muted, #888); }
  mark { background: color-mix(in srgb, var(--accent, #6aa8e8) 40%, transparent); color: inherit; border-radius: 2px; }
  .note { color: var(--fg-muted, #888); font-style: italic; padding: 2px 0; }
  .foot { flex: none; padding: 3px 12px; font-size: 11.5px; color: var(--fg-muted, #888); border-top: 1px solid var(--border, #333); }
</style>
