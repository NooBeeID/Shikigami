<script lang="ts">
  import { untrack } from 'svelte';
  import type { Tab } from '../layout/model';
  import { layout } from '../../lib/stores/layout';
  import {
    inspectContainer, containerStats, parseDockerError, stateTone, relativeFrom,
    type Detail, type Stats, type DockerError,
  } from './client';
  import { dockerList, holdContainerPolling } from './store';
  import ActionButtons from './ActionButtons.svelte';
  import DetailView from './DetailView.svelte';
  import LogView from './LogView.svelte';
  import ErrorBox from './ErrorBox.svelte';

  let { pane, paneId, visible }: { pane: Tab; paneId?: string; visible: boolean } = $props();

  const POLL_MS = 5000;
  const id = untrack(() => pane.sourceId ?? '');
  let view = $state<'info' | 'logs'>(untrack(() => (pane.viewId === 'logs' ? 'logs' : 'info')));
  let detail = $state<Detail | null>(null);
  let stats = $state<Stats | null>(null);
  let err = $state<DockerError | null>(null);
  let actionErr = $state('');
  let loaded = $state(false);

  // Nama/state terbaru dari daftar bersama (polling milik panel/pane yang terlihat).
  let row = $derived($dockerList.containers.find((c) => c.id === id || (id.length >= 12 && c.id.startsWith(id.slice(0, 12)))));
  let cstate = $derived(detail?.state ?? row?.state ?? '');
  let name = $derived(detail?.name || row?.name || pane.title || id);

  let seq = 0;
  async function load() {
    const my = ++seq;
    try {
      const d = await inspectContainer(id);
      if (my !== seq) return;
      detail = d;
      err = null;
      if (d.running) {
        containerStats(id).then((s) => { if (my === seq) stats = s; }).catch(() => { if (my === seq) stats = null; });
      } else {
        stats = null;
      }
    } catch (e) {
      if (my !== seq) return;
      err = parseDockerError(e);
    } finally {
      if (my === seq) loaded = true;
    }
  }

  // Polling detail hanya saat pane terlihat; berhenti saat tersembunyi atau dilepas.
  $effect(() => {
    if (!visible || !id) return;
    const release = holdContainerPolling();
    untrack(() => { void load(); });
    const t = setInterval(() => { void load(); }, POLL_MS);
    return () => { release(); clearInterval(t); seq++; };
  });

  // Judul tab mengikuti nama container.
  $effect(() => {
    const n = name;
    if (n && paneId && pane.title !== n) untrack(() => layout.renameTab(paneId, pane.id, n));
  });

  // Hormati permintaan membuka langsung ke log (mis. dari tombol log di daftar).
  $effect(() => {
    if (pane.viewId === 'logs') view = 'logs';
  });

  let startedAgo = $derived(detail?.running && detail.startedAt ? relativeFrom(Date.parse(detail.startedAt)) : '');
</script>

<div class="dk-pane" hidden={!visible}>
  <div class="head">
    <div class="l1">
      <span class="dot {stateTone(cstate)}" aria-hidden="true"></span>
      <span class="title" title={name}>{name}</span>
      <span class="st">{cstate}{#if startedAgo} · {startedAgo}{/if}</span>
      <span class="grow"></span>
      {#if cstate}
        <ActionButtons {id} status={cstate} {name} onerror={(m) => (actionErr = m)} ondone={() => void load()} />
      {/if}
      <button type="button" class="ref" onclick={() => void load()}>Segarkan</button>
    </div>
    {#if detail}<div class="l2" title={detail.image}>{detail.image}</div>{/if}
    <div class="tabs" role="tablist">
      <button type="button" role="tab" aria-selected={view === 'info'} class:on={view === 'info'} onclick={() => (view = 'info')}>Detail</button>
      <button type="button" role="tab" aria-selected={view === 'logs'} class:on={view === 'logs'} onclick={() => (view = 'logs')}>Log</button>
    </div>
  </div>
  {#if actionErr}<div class="aerr" role="alert">{actionErr}</div>{/if}

  {#if err && !detail}
    <ErrorBox error={err} onretry={() => void load()} />
  {:else if view === 'info'}
    {#if detail}
      {#if err}<ErrorBox error={err} onretry={() => void load()} />{/if}
      <DetailView {detail} {stats} />
    {:else if !loaded}
      <p class="muted">Memuat...</p>
    {/if}
  {/if}
  {#if view === 'logs'}
    <LogView {id} active={visible} running={detail?.running ?? row?.state === 'running'} />
  {/if}
</div>

<style>
  .dk-pane { display: flex; flex-direction: column; height: 100%; min-height: 0; color: var(--fg, #ddd); }
  .dk-pane[hidden] { display: none; }
  .head { flex: none; padding: 8px 12px 0; border-bottom: 1px solid var(--border, #333); background: var(--bg-elev, #222); display: flex; flex-direction: column; gap: 4px; }
  .l1 { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 8px; font-size: 14px; }
  .title { font-weight: 600; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 100%; }
  .st { font-size: 12px; color: var(--fg-muted, #888); }
  .grow { flex: 1; }
  .l2 { font-size: 12px; color: var(--fg-muted, #888); font-family: ui-monospace, Menlo, monospace; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .dot { flex: none; width: 9px; height: 9px; border-radius: 50%; background: var(--fg-muted, #888); }
  .dot.ok { background: var(--ok, #5cb85c); }
  .dot.warn { background: var(--warn, #e0a030); }
  .dot.bad { background: var(--danger, #e49a9a); }
  .ref {
    background: var(--bg-elev, #222); color: var(--fg, #ddd); border: 1px solid var(--border, #333);
    border-radius: 4px; padding: 2px 8px; font-size: 12.5px; cursor: pointer;
  }
  .ref:hover { background: var(--bg-hover, #2c2c2c); }
  .tabs { display: flex; gap: 2px; margin-top: 4px; }
  .tabs button {
    background: transparent; border: 0; border-bottom: 2px solid transparent; color: var(--fg-muted, #888);
    padding: 4px 12px; font-size: 13px; cursor: pointer;
  }
  .tabs button.on { color: var(--fg, #ddd); border-bottom-color: var(--accent, #6aa8e8); }
  .tabs button:focus-visible, .ref:focus-visible { outline: 2px solid var(--accent, #6aa8e8); outline-offset: -2px; }
  .muted { margin: 0; padding: 8px 12px; color: var(--fg-muted, #888); font-size: 14px; }
  .aerr { margin: 6px 12px 0; padding: 6px 10px; font-size: 12.5px; color: var(--danger, #e49a9a); border: 1px solid var(--border, #333); border-radius: 6px; }
</style>
