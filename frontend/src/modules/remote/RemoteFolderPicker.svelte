<script lang="ts">
  import Modal from '../settings/Modal.svelte';
  import { call } from '../../lib/ipc';
  import { hostState, pickRequest, type BrowseResult } from './host';

  let cur = $state<BrowseResult | null>(null);
  let pathInput = $state('');
  let loading = $state(false);
  let error = $state('');
  let showHidden = $state(false);

  const req = $derived($pickRequest);
  const hostName = $derived($hostState.active);

  async function go(path: string) {
    loading = true;
    error = '';
    try {
      const r = await call<BrowseResult>('fs.browse', { path, showHidden });
      cur = r;
      pathInput = r.path;
      try { localStorage.setItem('shikigami.remote.lastDir.' + hostName, r.path); } catch { /* abaikan */ }
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    if (!req) {
      cur = null;
      return;
    }
    let start = '';
    try { start = localStorage.getItem('shikigami.remote.lastDir.' + hostName) ?? ''; } catch { /* abaikan */ }
    void go(start);
  });

  function choose() {
    if (cur) req?.resolve(cur.path);
  }
  function cancel() {
    req?.resolve(null);
  }
  function onPathKey(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault();
      void go(pathInput);
    }
  }
</script>

<Modal open={!!req} onclose={cancel} title={`Pilih folder di ${hostName || 'server'}`}>
  <div class="picker">
    <div class="bar">
      <button type="button" class="nav" disabled={!cur?.parent} onclick={() => cur && void go(cur.parent)} title="Naik satu tingkat" aria-label="Naik satu tingkat">↑</button>
      <button type="button" class="nav" disabled={!cur} onclick={() => cur && void go(cur.home)} title="Home" aria-label="Home">⌂</button>
      <input class="path" type="text" bind:value={pathInput} onkeydown={onPathKey} spellcheck="false" aria-label="Path di server" />
      <label class="hid"><input type="checkbox" bind:checked={showHidden} onchange={() => cur && void go(cur.path)} /> tersembunyi</label>
    </div>
    <div class="list" role="listbox" aria-label="Sub-folder">
      {#if loading}
        <div class="muted">Memuat…</div>
      {:else if cur}
        {#each cur.entries as e (e.path)}
          <button type="button" class="row" role="option" aria-selected="false" onclick={() => void go(e.path)}>
            <span class="ico" aria-hidden="true">📁</span>{e.name}
          </button>
        {:else}
          <div class="muted">Tidak ada sub-folder.</div>
        {/each}
      {/if}
    </div>
    {#if error}<div class="err" role="alert">{error}</div>{/if}
    <div class="actions">
      <span class="sel" title={cur?.path ?? ''}>{cur?.path ?? ''}</span>
      <button type="button" onclick={cancel}>Batal</button>
      <button type="button" class="primary" disabled={!cur} onclick={choose}>Pilih folder ini</button>
    </div>
  </div>
</Modal>

<style>
  .picker { display: flex; flex-direction: column; gap: 8px; box-sizing: border-box; width: 100%; padding: 14px 16px; }
  .bar { display: flex; gap: 6px; align-items: center; }
  .nav { width: 30px; height: 30px; border: 1px solid var(--border, #444); background: var(--bg-elev, #222); color: var(--fg, inherit); border-radius: 4px; cursor: pointer; }
  .nav:disabled { opacity: 0.4; cursor: default; }
  .path { flex: 1; min-width: 0; box-sizing: border-box; padding: 5px 8px; font: 13px ui-monospace, Consolas, monospace; background: var(--bg, #111); color: var(--fg, inherit); border: 1px solid var(--border, #444); border-radius: 4px; }
  .hid { font-size: 12px; color: var(--fg-muted, #888); white-space: nowrap; }
  .list { height: 280px; overflow: auto; border: 1px solid var(--border, #444); border-radius: 4px; background: var(--bg, #111); }
  .row { display: flex; gap: 8px; width: 100%; padding: 5px 10px; background: transparent; border: none; color: var(--fg, inherit); font-size: 14px; text-align: left; cursor: pointer; }
  .row:hover, .row:focus-visible { background: var(--bg-hover, #333); outline: none; }
  .muted { padding: 12px; color: var(--fg-muted, #888); font-size: 14px; }
  .err { color: var(--danger, #f85149); font-size: 13px; }
  .actions { display: flex; gap: 8px; align-items: center; }
  .sel { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--fg-muted, #888); font-size: 12px; font-family: ui-monospace, Consolas, monospace; }
  button { padding: 6px 12px; border-radius: 4px; border: 1px solid var(--border, #444); background: var(--bg-elev, #222); color: var(--fg, inherit); cursor: pointer; font-size: 14px; }
  button.primary { background: var(--accent, #2f6fed); border-color: var(--accent, #2f6fed); color: #fff; }
  button:disabled { opacity: 0.5; cursor: default; }
</style>
