<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import type { Snippet } from 'svelte';
  import type { Tab } from '../layout/model';
  import { layout } from '../../lib/stores/layout';
  import { openBrowser, closeBrowser, normalizeUrl } from './client';

  // Titik ekstensi untuk tiket berikutnya (02/05/06):
  // - toolbar-extra: snippet tanpa argumen, dirender di toolbar tepat setelah address bar/tombol Go.
  // - viewport-wrapper: snippet yang menerima snippet iframe sebagai argumen dan membungkusnya;
  //   default merender iframe polos.
  let { pane, paneId, visible, toolbarExtra, viewportWrapper }: {
    pane: Tab;
    paneId: string;
    visible: boolean;
    toolbarExtra?: Snippet;
    viewportWrapper?: Snippet<[Snippet]>;
  } = $props();

  let input = $state(untrack(() => pane.url ?? ''));
  let sessionId = $state('');
  let proxyUrl = $state('');
  let error = $state('');
  let loading = $state(false);
  let seq = 0;
  let destroyed = false;

  function messageOf(e: unknown): string {
    const m = e instanceof Error ? e.message : String(e);
    return m || 'Gagal membuka URL.';
  }

  async function load(raw: string) {
    const url = normalizeUrl(raw);
    if (!url) {
      error = 'Masukkan URL terlebih dahulu.';
      return;
    }
    input = url;
    const my = ++seq;
    loading = true;
    error = '';
    const old = sessionId;
    if (old) {
      sessionId = '';
      proxyUrl = '';
      await closeBrowser(old).catch(() => {});
    }
    try {
      const s = await openBrowser(url);
      if (my !== seq || destroyed) {
        void closeBrowser(s.sessionId).catch(() => {});
        return;
      }
      sessionId = s.sessionId;
      proxyUrl = s.proxyUrl;
    } catch (e) {
      if (my === seq) error = messageOf(e);
    } finally {
      if (my === seq) loading = false;
    }
  }

  $effect(() => {
    untrack(() => { if (input) void load(input); });
  });

  onDestroy(() => {
    destroyed = true;
    seq++;
    if (sessionId) void closeBrowser(sessionId).catch(() => {});
  });

  // Pesan dari script bantu: hanya title yang dipakai (url diabaikan; milik tiket 02).
  $effect(() => {
    if (!proxyUrl || !sessionId) return;
    let origin = '';
    try { origin = new URL(proxyUrl).origin; } catch { return; }
    const sid = sessionId;
    const onMsg = (ev: MessageEvent) => {
      if (ev.origin !== origin) return;
      const d = ev.data as { src?: unknown; sessionId?: unknown; type?: unknown; title?: unknown } | null;
      if (!d || typeof d !== 'object' || d.src !== 'shikigami-browser' || d.sessionId !== sid) return;
      if (d.type === 'nav' && typeof d.title === 'string' && d.title.trim()) {
        const t = d.title.trim().slice(0, 120);
        if (t !== pane.title) layout.renameTab(paneId, pane.id, t);
      }
    };
    window.addEventListener('message', onMsg);
    return () => window.removeEventListener('message', onMsg);
  });
</script>

{#snippet frame()}
  {#if proxyUrl}
    <iframe class="frame" title="Browser" src={proxyUrl}
      sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-modals"
      referrerpolicy="no-referrer"></iframe>
  {:else if loading}<div class="hint">Memuat...</div>
  {:else if !error}<div class="hint">Masukkan URL lalu tekan Enter.</div>{/if}
{/snippet}

<div class="browser-tab" hidden={!visible}>
  <div class="toolbar">
    <input class="address" type="text" bind:value={input} placeholder="http://localhost:5173"
      spellcheck="false" autocomplete="off"
      onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); void load(input); } }} />
    <button class="go" onclick={() => void load(input)} disabled={loading}>Go</button>
    {@render toolbarExtra?.()}
  </div>
  {#if error}<div class="error" role="alert">{error}</div>{/if}
  <div class="viewport">
    {#if viewportWrapper}{@render viewportWrapper(frame)}{:else}{@render frame()}{/if}
  </div>
</div>

<style>
  .browser-tab { display: flex; flex-direction: column; height: 100%; min-height: 0; color: var(--fg, #ddd); }
  .browser-tab[hidden] { display: none; }
  .toolbar { flex: none; display: flex; gap: 6px; align-items: center; padding: 6px 8px; border-bottom: 1px solid var(--border, #333); background: var(--bg-elev, #222); }
  .address { flex: 1; min-width: 0; padding: 4px 8px; font-size: 13px; background: var(--bg, #181818); color: var(--fg, #ddd); border: 1px solid var(--border, #333); border-radius: 6px; font-family: ui-monospace, Menlo, monospace; }
  .address:focus-visible, .go:focus-visible { outline: 2px solid var(--accent, #6aa8e8); outline-offset: -2px; }
  .go { padding: 4px 12px; font-size: 13px; background: var(--bg-elev, #222); color: var(--fg, #ddd); border: 1px solid var(--border, #333); border-radius: 6px; cursor: pointer; }
  .go:hover:not(:disabled) { background: var(--bg-hover, #2c2c2c); }
  .go:disabled { opacity: 0.6; cursor: default; }
  .error { flex: none; margin: 6px 8px 0; padding: 6px 10px; font-size: 12.5px; color: var(--danger, #e49a9a); border: 1px solid var(--border, #333); border-radius: 6px; overflow-wrap: anywhere; }
  .viewport { flex: 1; min-height: 0; position: relative; }
  .frame { width: 100%; height: 100%; border: 0; background: #fff; display: block; }
  .hint { padding: 12px; color: var(--fg-muted, #888); font-size: 14px; }
</style>
