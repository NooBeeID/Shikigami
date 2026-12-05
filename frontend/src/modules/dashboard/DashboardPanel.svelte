<script lang="ts">
  import { onMount } from 'svelte';
  import { agentRows, groupRows } from './store';
  import { STATUS_ORDER, STATUS_LABEL } from './types';
  import type { AgentStatus } from './types';
  import { ensureActivityStore } from '../activity/store';
  import AgentRow from './AgentRow.svelte';

  const DONE_LIMIT = 10;
  let now = $state(Date.now());
  let doneOpen = $state(true);
  let visible = $state(typeof document === 'undefined' ? true : !document.hidden);

  const groups = $derived(groupRows($agentRows));
  const total = $derived($agentRows.length);
  const visibleGroups = $derived(STATUS_ORDER.filter((s) => groups[s].length > 0));
  const doneRows = $derived(groups.done.slice(0, DONE_LIMIT));
  const doneHidden = $derived(Math.max(0, groups.done.length - DONE_LIMIT));
  const counts = $derived(
    Object.fromEntries(STATUS_ORDER.map((s) => [s, groups[s].length])) as Record<AgentStatus, number>,
  );

  onMount(() => {
    ensureActivityStore();
  });

  $effect(() => {
    const onVis = () => {
      visible = !document.hidden;
      if (visible) now = Date.now();
    };
    document.addEventListener('visibilitychange', onVis);
    return () => document.removeEventListener('visibilitychange', onVis);
  });

  $effect(() => {
    if (!visible) return;
    now = Date.now();
    const id = setInterval(() => {
      now = Date.now();
    }, 1000);
    return () => clearInterval(id);
  });
</script>

<div class="panel rows-root">
  <div class="sb-head"><span class="sb-title">Dashboard</span></div>
  <div class="summary" role="group" aria-label="Ringkasan sesi agent">
    {#each STATUS_ORDER as s (s)}
      <span class="chip chip-{s}"><span class="dot dot-{s}" aria-hidden="true"></span>{STATUS_LABEL[s]} {counts[s]}</span>
    {/each}
  </div>

  {#if total === 0}
    <div class="sb-empty">Belum ada sesi agent</div>
  {:else}
    {#each visibleGroups as s (s)}
      <section class="group" aria-label={STATUS_LABEL[s]}>
        {#if s === 'done'}
          <button type="button" class="group-head toggle" aria-expanded={doneOpen} onclick={() => (doneOpen = !doneOpen)}>
            <span class="caret" aria-hidden="true">{doneOpen ? '▾' : '▸'}</span><span class="grow">{STATUS_LABEL[s]}</span> <span class="sb-count">{groups.done.length}</span>
          </button>
          {#if doneOpen}
            <div role="list" aria-label={STATUS_LABEL[s]}>
              {#each doneRows as row (row.sessionId)}<AgentRow {row} {now} />{/each}
            </div>
            {#if doneHidden > 0}<div class="more">+{doneHidden} lainnya</div>{/if}
          {/if}
        {:else}
          <div class="group-head"><span class="grow">{STATUS_LABEL[s]}</span> <span class="sb-count">{groups[s].length}</span></div>
          <div role="list" aria-label={STATUS_LABEL[s]}>
            {#each groups[s] as row (row.sessionId)}<AgentRow {row} {now} />{/each}
          </div>
        {/if}
      </section>
    {/each}
  {/if}
</div>

<style>
  .panel { padding: 0 0 10px; overflow-y: auto; height: 100%; color: var(--fg); font-size: 13px; }
  .summary { display: flex; flex-wrap: wrap; gap: 6px; padding: 0 12px 8px; }
  .chip { display: inline-flex; align-items: center; gap: 6px; padding: 2px 9px; font-size: 11.5px; border: 1px solid var(--border); border-radius: 999px; background: var(--bg); }
  .dot { width: 7px; height: 7px; border-radius: 50%; flex: none; }
  .dot-waiting { background: var(--warn, #f5a524); }
  .dot-running { background: var(--ok, #30a46c); }
  .dot-idle { background: var(--fg-muted, #8b8d98); }
  .dot-done { background: var(--accent, #3e63dd); }
  .group-head { display: flex; align-items: center; gap: 6px; margin: 8px 8px 2px; padding: 0 8px; height: 26px; font-size: 11px; font-weight: 600; letter-spacing: 0.07em; text-transform: uppercase; color: var(--fg-muted); }
  .grow { flex: 1; min-width: 0; text-align: left; }
  .toggle { width: calc(100% - 16px); font: inherit; font-size: 11px; font-weight: 600; letter-spacing: 0.07em; text-transform: uppercase; background: none; border: 0; border-radius: var(--sb-radius); cursor: pointer; color: var(--fg-muted); }
  .toggle:hover, .toggle:focus-visible { background: var(--bg-hover); color: var(--fg); }
  .toggle:focus-visible { outline: 2px solid var(--accent); outline-offset: -1px; }
  .caret { display: inline-block; width: 10px; font-size: 10px; text-align: center; }
  .more { padding: 6px 16px; font-size: 12px; color: var(--fg-muted); }
</style>
