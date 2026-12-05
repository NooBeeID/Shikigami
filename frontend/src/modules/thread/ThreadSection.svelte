<script lang="ts">
  import { activeWorkspaceId } from '../../lib/stores';
  import { statusStore } from '../status/store';
  import { ReadyBadge } from './close';
  import NewThreadDialog from './NewThreadDialog.svelte';
  import { onMount, tick } from 'svelte';
  import { openThreadPane, threadError, threadPanelState, threads } from './thread-store';

  let dialogOpen = $state(false);
  let scroller: HTMLDivElement | undefined = $state();

  function saveScroll(): void {
    if (scroller) threadPanelState.set({ scrollTop: scroller.scrollTop });
  }

  onMount(() => {
    // Pulihkan setelah daftar dirender. Penyimpanan dilakukan lewat onscroll,
    // karena saat unmount elemen bisa sudah lepas dan scrollTop terbaca 0.
    void tick().then(() => {
      if (scroller) scroller.scrollTop = $threadPanelState.scrollTop;
    });
    return () => {
      if (scroller?.isConnected) saveScroll();
    };
  });

  function masterActive(t: (typeof $threads)[number]): boolean {
    const m = t.participants.find((p) => p.role === 'master');
    return !!m && $statusStore[m.sessionId]?.status === 'running';
  }
</script>

<section>
  <div class="sb-head">
    <span class="sb-title">Thread</span>
    <button type="button" class="sb-icon" title="Thread baru" aria-label="Thread baru" disabled={!$activeWorkspaceId} onclick={() => (dialogOpen = true)}>＋</button>
  </div>
  {#if $threadError}<div class="sb-err">{$threadError}</div>{/if}
  <div class="scroll" bind:this={scroller} onscroll={saveScroll}>
  <ul>
    {#each $threads as t (t.id)}
      {@const active = masterActive(t)}
      <li>
        <button type="button" class="sb-row row" class:closed={t.state === 'closed'} onclick={() => openThreadPane(t)}>
          <span class="dot" class:on={active} title={active ? 'aktif' : 'idle'}></span>
          <span class="title">{t.title}</span>
          <ReadyBadge thread={t} />
          {#if t.state === 'closed'}<span class="sb-chip">ditutup</span>{/if}
        </button>
      </li>
    {:else}
      <li class="sb-empty">Belum ada thread</li>
    {/each}
  </ul>
  </div>
  <NewThreadDialog open={dialogOpen} onclose={() => (dialogOpen = false)} />
</section>

<style>
  section { display: flex; flex-direction: column; height: 100%; min-height: 0; box-sizing: border-box; }
  .scroll { flex: 1; min-height: 0; overflow-y: auto; padding: 0 8px 10px; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 1px; }
  .row { padding-left: 10px; }
  .row.closed { opacity: 0.5; }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--fg-muted); opacity: 0.6; flex: none; }
  .dot.on { background: var(--ok); opacity: 1; box-shadow: 0 0 0 3px color-mix(in srgb, var(--ok) 25%, transparent); }
  .title { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
