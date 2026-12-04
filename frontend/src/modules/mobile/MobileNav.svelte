<script lang="ts">
  import { railItems } from '../shell/registry';
  import RailBadge from '../shell/RailBadge.svelte';
  import { leftSidebar, setActiveRail, resolveActiveRail, DEFAULT_RAIL, setRightTab } from '../../lib/stores/shell';
  import { mobileView, showView } from '../../lib/mobile';
  import { openSettings } from '../settings';

  const items = railItems();
  const others = $derived($items.filter((i) => i.id !== DEFAULT_RAIL));
  const agents = $derived($items.find((i) => i.id === DEFAULT_RAIL));
  const activeRail = $derived(resolveActiveRail($items, $leftSidebar.activeRail));

  let sheet = $state(false);

  const onSessions = $derived($mobileView === 'left' && activeRail === DEFAULT_RAIL);
  const onOther = $derived($mobileView === 'left' && activeRail !== DEFAULT_RAIL);

  function goSessions() {
    setActiveRail(DEFAULT_RAIL);
    showView('left');
    sheet = false;
  }
  function goTerminal() {
    showView('center');
    sheet = false;
  }
  function goFiles() {
    setRightTab('files');
    showView('right');
    sheet = false;
  }
  function pickOther(id: string) {
    setActiveRail(id);
    showView('left');
    sheet = false;
  }
  function openSet() {
    sheet = false;
    openSettings();
  }

  $effect(() => {
    if (!sheet) return;
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') sheet = false;
    };
    window.addEventListener('keydown', key);
    return () => window.removeEventListener('keydown', key);
  });
</script>

<nav class="mnav" aria-label="Navigasi utama">
  <button type="button" class="nb" class:active={onSessions} aria-current={onSessions ? 'page' : undefined} onclick={goSessions}>
    <span class="ic">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="6" rx="1.5" /><rect x="3" y="14" width="18" height="6" rx="1.5" /><path d="M7 7h.01M7 17h.01" /></svg>
      {#if agents?.badge}<RailBadge badge={agents.badge} />{/if}
    </span>
    <span class="lb">Sesi</span>
  </button>
  <button type="button" class="nb" class:active={$mobileView === 'center'} aria-current={$mobileView === 'center' ? 'page' : undefined} onclick={goTerminal}>
    <span class="ic">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2" /><path d="M7 9l3 3-3 3M12 15h5" /></svg>
    </span>
    <span class="lb">Terminal</span>
  </button>
  <button type="button" class="nb" class:active={$mobileView === 'right'} aria-current={$mobileView === 'right' ? 'page' : undefined} onclick={goFiles}>
    <span class="ic">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 6a2 2 0 0 1 2-2h4l2 2h6a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z" /></svg>
    </span>
    <span class="lb">File</span>
  </button>
  <button type="button" class="nb" class:active={onOther || sheet} aria-haspopup="dialog" aria-expanded={sheet} onclick={() => (sheet = !sheet)}>
    <span class="ic">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 7h16M4 12h16M4 17h16" /></svg>
    </span>
    <span class="lb">Lainnya</span>
  </button>
</nav>

{#if sheet}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="scrim" onclick={() => (sheet = false)}></div>
  <div class="sheet" role="dialog" aria-label="Menu lainnya">
    <div class="grab" aria-hidden="true"></div>
    {#each others as it (it.id)}
      {@const Icon = it.icon}
      <button type="button" class="row" class:active={onOther && activeRail === it.id} onclick={() => pickOther(it.id)}>
        <span class="ric"><Icon /></span>
        <span>{it.title}</span>
        {#if it.badge}<RailBadge badge={it.badge} />{/if}
      </button>
    {/each}
    <button type="button" class="row" onclick={openSet}>
      <span class="ric">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3" /><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z" /></svg>
      </span>
      <span>Pengaturan</span>
    </button>
  </div>
{/if}

<style>
  .mnav {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    background: var(--bg-elev);
    border-top: 1px solid var(--border);
    padding-bottom: env(safe-area-inset-bottom, 0px);
    z-index: 40;
  }
  .nb {
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 2px;
    min-height: var(--mnav-h, 56px); padding: 6px 4px; border: 0; border-radius: 0; background: transparent;
    color: var(--fg-muted); font-size: 11px; -webkit-tap-highlight-color: transparent;
  }
  .nb:hover:not(:disabled) { background: transparent; }
  .nb.active { color: var(--accent); }
  .nb:active { background: var(--bg-hover); }
  .ic { position: relative; display: grid; place-items: center; width: 26px; height: 26px; }
  .ic :global(svg) { width: 24px; height: 24px; }
  .lb { line-height: 1.1; }

  .scrim { position: fixed; inset: 0; z-index: 2500; background: rgba(0, 0, 0, 0.45); }
  .sheet {
    position: fixed; left: 0; right: 0; bottom: 0; z-index: 2501;
    display: flex; flex-direction: column; gap: 2px;
    padding: 8px 8px calc(8px + env(safe-area-inset-bottom, 0px));
    background: var(--bg-elev); border-top: 1px solid var(--border); border-radius: 16px 16px 0 0;
    box-shadow: 0 -10px 30px rgba(0, 0, 0, 0.35);
  }
  .grab { width: 40px; height: 4px; border-radius: 2px; background: var(--border); margin: 2px auto 8px; }
  .row {
    position: relative; display: flex; align-items: center; gap: 14px; width: 100%;
    min-height: 52px; padding: 0 14px; border: 0; border-radius: 10px; background: transparent;
    color: var(--fg); font-size: 16px; text-align: left;
  }
  .row:active, .row.active { background: var(--bg-hover); }
  .ric { display: grid; place-items: center; width: 26px; height: 26px; color: var(--fg-muted); }
  .ric :global(svg) { width: 24px; height: 24px; }
</style>
