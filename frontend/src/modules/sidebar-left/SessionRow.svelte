<script lang="ts">
  import type { Session } from '../../lib/stores';
  import { killSession, providers } from '../../lib/stores';
  import { layout } from '../../lib/stores/layout';
  import { focusOrOpenSession, sessionTitle } from '../shell';
  import StatusBadge from '../status/StatusBadge.svelte';
  import { ReviewBadge } from '../review';
  import { errMessage } from '../workspace/errors';
  import { sessionMenuItems } from './registry';

  const menuItems = sessionMenuItems();

  let { session, inLayout, onerror }: { session: Session; inLayout: boolean; onerror: (msg: string) => void } = $props();

  let menuOpen = $state(false);
  let confirming = $state(false);
  let root: HTMLElement | undefined = $state();

  // Baca layout dan providers agar judul ikut reaktif.
  const title = $derived.by(() => {
    void $layout;
    void $providers;
    return sessionTitle(session.id);
  });
  const exited = $derived(session.status === 'exited');
  const badge = $derived(
    session.providerId === 'claude' ? 'CL'
      : session.providerId === 'codex' ? 'CX'
      : session.providerId === 'shell' ? 'SH'
      : session.providerId.slice(0, 2).toUpperCase(),
  );

  $effect(() => {
    if (!menuOpen) return;
    const onDown = (e: PointerEvent) => {
      if (root && !root.contains(e.target as Node)) closeMenu();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') closeMenu();
    };
    window.addEventListener('pointerdown', onDown);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('pointerdown', onDown);
      window.removeEventListener('keydown', onKey);
    };
  });

  function closeMenu() {
    menuOpen = false;
    confirming = false;
  }

  function openIt() {
    if (!focusOrOpenSession(session.id)) onerror('Sesi tidak ditemukan');
  }

  async function kill() {
    try {
      await killSession(session.id);
    } catch (e) {
      onerror(errMessage(e));
    }
    closeMenu();
  }
</script>

<div class="row" class:exited bind:this={root} data-session-id={session.id}>
  <button type="button" class="main" onclick={openIt} title={title}>
    <StatusBadge sessionId={session.id} compact />
    <span class="title">{title}</span>
    <ReviewBadge sessionId={session.id} />
    <span class="sb-chip">{badge}</span>
    {#if inLayout}<span class="in" title="Tampil di layout" aria-label="Tampil di layout"></span>{/if}
  </button>
  <button
    type="button"
    class="more"
    aria-label="Menu sesi"
    aria-haspopup="menu"
    aria-expanded={menuOpen}
    onclick={(e) => { e.stopPropagation(); menuOpen = !menuOpen; confirming = false; }}
  >…</button>
  {#if menuOpen}
    <div class="menu sb-menu" role="menu">
      {#if confirming}
        <div class="ask">Akhiri sesi ini?</div>
        <div class="btns">
          <button type="button" class="sb-btn" onclick={() => (confirming = false)}>Batal</button>
          <button type="button" class="sb-btn primary danger-fill" onclick={kill}>Akhiri</button>
        </div>
      {:else}
        <button type="button" class="sb-menu-item" role="menuitem" onclick={() => { openIt(); closeMenu(); }}>Buka di layout</button>
        {#each $menuItems as It (It.id)}
          <It.component sessionId={session.id} onDone={closeMenu} />
        {/each}
        <button type="button" class="sb-menu-item danger" role="menuitem" disabled={exited} onclick={() => (confirming = true)}>Akhiri sesi</button>
      {/if}
    </div>
  {/if}
</div>

<style>
  .row { position: relative; display: flex; align-items: center; min-width: 0; border-radius: var(--sb-radius); }
  .row:hover, .row:focus-within { background: var(--bg-hover); }
  .row.exited { opacity: 0.5; }
  .main { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; text-align: left; font: inherit; font-size: 13px; color: var(--fg); background: transparent; border: 0; border-radius: var(--sb-radius); padding: 6px 4px 6px 24px; min-height: 32px; cursor: pointer; }
  .main:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .title { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .in { width: 6px; height: 6px; border-radius: 50%; background: var(--accent); flex: none; }
  .more { flex: none; width: 24px; height: 24px; margin-right: 4px; padding: 0; display: grid; place-items: center; font-size: 15px; line-height: 1; letter-spacing: 1px; color: var(--fg-muted); background: transparent; border: 0; border-radius: 5px; cursor: pointer; opacity: 0; }
  .row:hover .more, .row:focus-within .more, .more[aria-expanded='true'] { opacity: 1; }
  .more:hover { color: var(--fg); background: var(--border); }
  .menu { position: absolute; top: 100%; right: 4px; min-width: 150px; }
  .ask { font-size: 12.5px; padding: 4px 8px; }
  .btns { display: flex; gap: 4px; padding: 0 4px 2px; }
  .btns button { flex: 1; justify-content: center; }
  .danger-fill { background: var(--danger); border-color: var(--danger); }
  .danger-fill:hover:not(:disabled) { background: color-mix(in srgb, var(--danger) 85%, black); }
</style>
