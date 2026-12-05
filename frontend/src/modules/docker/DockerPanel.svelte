<script lang="ts">
  import { layout } from '../../lib/stores/layout';
  import { inWails } from '../../lib/ipc';
  import { dockerList, holdContainerPolling, refreshContainers } from './store';
  import {
    matchesFilter, relativeAge, stateTone, portLabel, isUnreachable,
    type Container, type StateFilter,
  } from './client';
  import ActionButtons from './ActionButtons.svelte';
  import ErrorBox from './ErrorBox.svelte';

  let filter = $state<StateFilter>('all');
  let query = $state('');
  let now = $state(Date.now());
  let actionErr = $state('');

  // Polling hanya selama panel terpasang (rail lain aktif => komponen dilepas) dan jendela terlihat.
  $effect(() => {
    if (!inWails) return;
    const release = holdContainerPolling();
    const t = setInterval(() => { now = Date.now(); }, 30000);
    return () => { release(); clearInterval(t); };
  });

  let st = $derived($dockerList);
  let hideList = $derived(isUnreachable(st.error));
  let rows = $derived(st.containers.filter((c) => matchesFilter(c, filter, query)));
  let counts = $derived({
    all: st.containers.length,
    running: st.containers.filter((c) => c.state === 'running').length,
  });

  function open(c: Container, view: 'info' | 'logs' = 'info') {
    layout.openPane({ kind: 'docker-container', sourceId: c.id, viewId: view, title: c.name });
  }
  function onKey(e: KeyboardEvent, c: Container) {
    if (e.target !== e.currentTarget) return;
    if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); open(c); }
  }

  const FILTERS: { id: StateFilter; label: string }[] = [
    { id: 'all', label: 'Semua' },
    { id: 'running', label: 'Berjalan' },
    { id: 'stopped', label: 'Berhenti' },
  ];
</script>

<section class="dk sb-panel" aria-label="Containers">
  <div class="sb-head">
    <span class="sb-title">Containers{#if st.status === 'ready'} · {counts.running}/{counts.all}{/if}</span>
    <button class="sb-icon" type="button" title="Segarkan" aria-label="Segarkan" onclick={() => void refreshContainers()}>&#8635;</button>
  </div>
  <div class="tools">
    <div class="seg" role="group" aria-label="Filter status">
      {#each FILTERS as f (f.id)}
        <button type="button" class:on={filter === f.id} aria-pressed={filter === f.id} onclick={() => (filter = f.id)}>{f.label}</button>
      {/each}
    </div>
    <input type="search" placeholder="Cari nama / image" aria-label="Cari container" bind:value={query} />
  </div>
  <div class="sb-scroll">
    {#if !inWails}
      <p class="sb-empty">Panel ini hanya tersedia saat terhubung ke daemon.</p>
    {:else}
      {#if st.error}
        <ErrorBox error={st.error} onretry={() => void refreshContainers()} />
      {/if}
      {#if actionErr}
        <div class="sb-err" role="alert">{actionErr}</div>
      {/if}
      {#if st.status === 'loading' && st.containers.length === 0}
        <p class="sb-empty">Memuat container...</p>
      {:else if !hideList}
        {#if st.status === 'ready' && st.containers.length === 0}
          <p class="sb-empty">Belum ada container.</p>
        {:else if st.containers.length > 0 && rows.length === 0}
          <p class="sb-empty">Tidak ada container yang cocok.</p>
        {/if}
        {#each rows as c (c.id)}
          <div class="row" role="button" tabindex="0" onclick={() => open(c)} onkeydown={(e) => onKey(e, c)}>
            <div class="l1">
              <span class="dot {stateTone(c.state)}" title={c.state} aria-label={c.state}></span>
              <span class="name" title={c.name}>{c.name}</span>
              <span class="acts" role="presentation" onclick={(e) => e.stopPropagation()} onkeydown={(e) => e.stopPropagation()}>
                <button type="button" class="logs" title="Lihat log" aria-label="Lihat log" onclick={() => open(c, 'logs')}>≡</button>
                <ActionButtons id={c.id} status={c.state} name={c.name} compact onerror={(m) => (actionErr = m)} />
              </span>
            </div>
            <div class="l2" title={c.image}>{c.image}</div>
            <div class="l3">
              <span class="status" title={c.status}>{c.status}</span>
              <span class="age">{relativeAge(c, now)}</span>
            </div>
            {#if c.ports.length > 0}
              <div class="ports" title={c.ports.join(', ')}>
                {#each c.ports.slice(0, 3) as p (p)}<span class="port">{portLabel(p)}</span>{/each}
                {#if c.ports.length > 3}<span class="port more">+{c.ports.length - 3}</span>{/if}
              </div>
            {/if}
          </div>
        {/each}
      {/if}
    {/if}
  </div>
</section>

<style>
  .tools { flex: none; display: flex; flex-direction: column; gap: 6px; padding: 0 12px 8px; }
  .seg { display: flex; border: 1px solid var(--border, #333); border-radius: 6px; overflow: hidden; }
  .seg button {
    flex: 1; padding: 3px 4px; font-size: 12px; background: transparent; color: var(--fg-muted, #888);
    border: 0; cursor: pointer;
  }
  .seg button + button { border-left: 1px solid var(--border, #333); }
  .seg button.on { background: color-mix(in srgb, var(--accent, #6aa8e8) 18%, transparent); color: var(--fg, #ddd); }
  .seg button:focus-visible, input:focus-visible { outline: 2px solid var(--accent, #6aa8e8); outline-offset: -1px; }
  input {
    width: 100%; box-sizing: border-box; padding: 4px 8px; font-size: 12.5px; color: var(--fg, #ddd);
    background: var(--bg-elev, #222); border: 1px solid var(--border, #333); border-radius: 6px;
  }
  .row {
    display: flex; flex-direction: column; gap: 2px; padding: 6px 8px; border-radius: 6px; cursor: pointer;
    min-width: 0;
  }
  .row:hover { background: var(--bg-hover, #2c2c2c); }
  .row:focus-visible { outline: 2px solid var(--accent, #6aa8e8); outline-offset: -2px; }
  .l1 { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
  .dot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--fg-muted, #888); }
  .dot.ok { background: var(--ok, #5cb85c); }
  .dot.warn { background: var(--warn, #e0a030); }
  .dot.bad { background: var(--danger, #e49a9a); }
  .acts { flex: none; display: inline-flex; align-items: center; }
  .logs {
    background: transparent; border: 0; color: var(--fg-muted, #888); cursor: pointer; font-size: 14px; padding: 0 6px;
    border-radius: 4px; line-height: 1.4;
  }
  .logs:hover { background: var(--bg-hover, #2c2c2c); color: var(--fg, #ddd); }
  .logs:focus-visible { outline: 2px solid var(--accent, #6aa8e8); }
  .l2, .status, .age { font-size: 11.5px; color: var(--fg-muted, #888); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .l2 { padding-left: 14px; font-family: ui-monospace, Menlo, monospace; }
  .l3 { display: flex; gap: 8px; padding-left: 14px; min-width: 0; }
  .status { flex: 1; min-width: 0; }
  .age { flex: none; }
  .ports { display: flex; flex-wrap: wrap; gap: 3px; padding-left: 14px; }
  .port {
    font-family: ui-monospace, Menlo, monospace; font-size: 11px; padding: 0 5px; border-radius: 4px;
    background: var(--bg-hover, #2c2c2c); color: var(--fg-muted, #aaa);
  }
</style>
