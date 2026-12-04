<script lang="ts">
  import { hostState, hosts, refreshHosts, connectHost } from './host';
  import { openSettings } from '../settings';

  let open = $state(false);
  let busy = $state('');
  let error = $state('');
  let root: HTMLDivElement | undefined = $state();

  const st = $derived($hostState);
  const label = $derived(st.active === '' ? 'Local' : st.active);
  const dot = $derived(st.state === 'connected' ? 'ok' : st.state === 'connecting' ? 'wait' : 'bad');

  async function toggle() {
    open = !open;
    error = '';
    if (open) await refreshHosts().catch(() => {});
  }

  async function pick(name: string) {
    if (name === st.active) {
      open = false;
      return;
    }
    busy = name || 'local';
    error = '';
    try {
      await connectHost(name); // memuat ulang UI bila berhasil
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = '';
    }
  }

  function manage() {
    open = false;
    openSettings('remote');
  }

  $effect(() => {
    if (!open) return;
    const down = (e: PointerEvent) => {
      if (root && !root.contains(e.target as Node)) open = false;
    };
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') open = false;
    };
    window.addEventListener('pointerdown', down);
    window.addEventListener('keydown', key);
    return () => {
      window.removeEventListener('pointerdown', down);
      window.removeEventListener('keydown', key);
    };
  });
</script>

<div class="wrap" bind:this={root}>
  <button type="button" class="chip" aria-haspopup="menu" aria-expanded={open} title="Pilih mesin tempat Shikigami bekerja" onclick={toggle}>
    <span class="dot {dot}" aria-hidden="true"></span>
    <span class="name">{label}</span>
    <svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true"><path d="M2 3.5l3 3 3-3" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" /></svg>
  </button>
  {#if open}
    <div class="menu" role="menu">
      <div class="title">Bekerja di</div>
      <button type="button" role="menuitem" class="item" class:cur={st.active === ''} disabled={!!busy} onclick={() => pick('')}>
        <span class="dot {st.active === '' ? dot : 'off'}" aria-hidden="true"></span>Local <span class="sub">mesin ini</span>
        {#if busy === 'local'}<span class="sub">menyambung…</span>{/if}
      </button>
      {#each $hosts as h (h.name)}
        <button type="button" role="menuitem" class="item" class:cur={st.active === h.name} disabled={!!busy} onclick={() => pick(h.name)}>
          <span class="dot {st.active === h.name ? dot : 'off'}" aria-hidden="true"></span>{h.name}
          <span class="sub">{h.target}{h.port ? ':' + h.port : ''}</span>
          {#if busy === h.name}<span class="sub">menyambung…</span>{/if}
        </button>
      {/each}
      <div class="sep" role="separator"></div>
      <button type="button" role="menuitem" class="item" onclick={manage}>Kelola server remote…</button>
      {#if error}<div class="err" role="alert">{error}</div>{/if}
    </div>
  {/if}
</div>

<style>
  .wrap { --wails-draggable: no-drag; position: relative; display: inline-flex; align-items: center; padding: 0 6px; }
  .chip {
    display: inline-flex; align-items: center; gap: 6px; height: 26px; padding: 0 9px;
    background: var(--bg-hover, #2f2f37); border: 1px solid var(--border, #444); border-radius: 13px;
    color: var(--fg, inherit); font-size: 12px; cursor: pointer;
  }
  .chip:hover, .chip[aria-expanded='true'] { border-color: var(--accent, #5b94ff); }
  .name { max-width: 120px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .dot { width: 8px; height: 8px; border-radius: 50%; flex: none; background: var(--fg-muted, #888); }
  .dot.ok { background: var(--ok, #4cc788); }
  .dot.wait { background: #e3b341; }
  .dot.bad { background: var(--danger, #ff6b81); }
  .dot.off { background: transparent; border: 1px solid var(--fg-muted, #888); }
  .menu {
    position: absolute; top: calc(100% + 4px); right: 0; z-index: 1000; min-width: 260px; padding: 4px;
    background: var(--bg-elev, #222); border: 1px solid var(--border, #444); border-radius: 6px;
    box-shadow: 0 6px 20px rgba(0, 0, 0, 0.35);
  }
  .title { padding: 4px 8px; font-size: 11px; color: var(--fg-muted, #888); text-transform: uppercase; letter-spacing: 0.05em; }
  .item {
    display: flex; align-items: center; gap: 8px; width: 100%; padding: 6px 8px; background: transparent; border: none;
    border-radius: 4px; color: var(--fg, inherit); font-size: 14px; text-align: left; cursor: pointer;
  }
  .item:hover:not(:disabled), .item:focus-visible { background: var(--bg-hover, #333); outline: none; }
  .item.cur { font-weight: 600; }
  .item:disabled { opacity: 0.6; cursor: default; }
  .sub { margin-left: auto; color: var(--fg-muted, #888); font-size: 12px; font-weight: 400; }
  .sep { height: 1px; margin: 4px 0; background: var(--border, #444); }
  .err { padding: 4px 8px; font-size: 13px; color: var(--danger, #f85149); max-width: 300px; }
</style>
