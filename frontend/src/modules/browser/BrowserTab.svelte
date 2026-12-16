<script lang="ts">
  import { onMount, onDestroy, untrack, tick } from 'svelte';
  import type { Snippet } from 'svelte';
  import { get } from 'svelte/store';
  import { findTab, type Tab } from '../layout/model';
  import { layout } from '../../lib/stores/layout';
  import { hostOf } from './client';
  import { normalizeUrl } from './tabs';
  import { ensureSession, releaseSession, shouldSuspend, openExternal } from './lifecycle';
  import { historyFor, dropHistory, canBack, canForward, current } from './history';
  import { subscribeNav } from './messages';
  import NavBar from './NavBar.svelte';
  import { browserExtensions, onBrowserReloadRequest } from './extensions';

  // Titik ekstensi untuk tiket berikutnya:
  // - toolbarExtra: snippet tanpa argumen, diteruskan ke NavBar sebagai `extra`.
  // - viewportWrapper: snippet yang menerima snippet iframe sebagai argumen dan membungkusnya.
  let { pane, paneId, visible, toolbarExtra, viewportWrapper }: {
    pane: Tab;
    paneId: string;
    visible: boolean;
    toolbarExtra?: Snippet;
    viewportWrapper?: Snippet<[Snippet]>;
  } = $props();

  const tabId = untrack(() => pane.id);
  const hist = historyFor(tabId);

  let currentUrl = $state(untrack(() => (pane.url ? normalizeUrl(pane.url) : null) ?? ''));
  let session = $state<{ sessionId: string; proxyUrl: string } | null>(null);
  let src = $state('');
  let loading = $state(false);
  let error = $state<string | null>(null);
  let suspended = $state(false);
  let reloadKey = $state(0);
  let iframeEl = $state<HTMLIFrameElement | null>(null);
  let rootEl: HTMLDivElement | undefined = $state();

  const locked = $derived(pane.browserConfig?.locked === true);

  let seq = 0;
  let destroyed = false;
  let loadTimer: ReturnType<typeof setTimeout> | undefined;
  let suspendTimer: ReturnType<typeof setTimeout> | undefined;
  let persistTimer: ReturnType<typeof setTimeout> | undefined;
  let pendingPersist: { url: string; title: string } | null = null;
  let unsubNav: (() => void) | undefined;
  let unsubReload: (() => void) | undefined;

  function messageOf(e: unknown): string {
    const m = e instanceof Error ? e.message : String(e);
    return m || 'Gagal membuka URL.';
  }

  function clearLoadTimer() {
    if (loadTimer !== undefined) clearTimeout(loadTimer);
    loadTimer = undefined;
  }

  function startLoadTimer(my: number) {
    clearLoadTimer();
    loadTimer = setTimeout(() => {
      loadTimer = undefined;
      if (my === seq && loading) {
        loading = false;
        error = 'Halaman tidak merespons dalam 30 detik.';
      }
    }, 30_000);
  }

  async function load(url: string): Promise<void> {
    const my = ++seq;
    clearLoadTimer();
    loading = true;
    error = null;
    suspended = false;
    try {
      const s = await ensureSession({ ...pane, url });
      if (my !== seq || destroyed) return;
      session = s;
      currentUrl = url;
      src = s.proxyUrl;
      reloadKey++;
      startLoadTimer(my);
    } catch (e) {
      if (my === seq && !destroyed) {
        loading = false;
        error = messageOf(e);
      }
    }
  }

  function persistNav(url: string, title: string) {
    pendingPersist = { url, title: (title || '').trim().slice(0, 120) || hostOf(url) };
    clearTimeout(persistTimer);
    persistTimer = setTimeout(flushPersist, 300);
  }

  function flushPersist() {
    clearTimeout(persistTimer);
    persistTimer = undefined;
    if (!pendingPersist) return;
    const p = pendingPersist;
    pendingPersist = null;
    layout.updateTab(paneId, tabId, { url: p.url, title: p.title });
  }

  function onNav(m: { url: string; title: string }) {
    clearLoadTimer();
    loading = false;
    error = null;
    currentUrl = m.url;
    hist.push({ url: m.url, title: m.title });
    persistNav(m.url, m.title);
  }

  function onNavigate(url: string) {
    hist.push({ url, title: '' });
    persistNav(url, '');
    void load(url);
  }
  function onBack() {
    if (!canBack(get(hist))) return;
    hist.back();
    const e = current(get(hist));
    if (e) { persistNav(e.url, e.title); void load(e.url); }
  }
  function onForward() {
    if (!canForward(get(hist))) return;
    hist.forward();
    const e = current(get(hist));
    if (e) { persistNav(e.url, e.title); void load(e.url); }
  }
  function onReload() {
    if (currentUrl) void load(currentUrl);
  }
  function onRetry() {
    onReload();
  }
  function onStop() {
    ++seq;
    clearLoadTimer();
    loading = false;
    try { iframeEl?.contentWindow?.stop(); } catch { src = 'about:blank'; }
  }
  function onOpenExternal() {
    if (currentUrl) openExternal(currentUrl);
  }
  function onToggleLock() {
    layout.updateTab(paneId, tabId, { browserConfig: { ...pane.browserConfig, locked: !locked } });
  }
  function onFrameLoad() {
    if (src === 'about:blank') return;
    clearLoadTimer();
    loading = false;
  }

  onMount(() => {
    if (currentUrl === '') {
      void tick().then(() => {
        if (visible) rootEl?.querySelector<HTMLInputElement>('input')?.focus();
      });
    } else {
      if (current(get(hist)) === null) hist.push({ url: currentUrl, title: pane.title ?? '' });
      if (shouldSuspend(visible, locked)) {
        suspended = true;
        src = 'about:blank';
      } else {
        void load(currentUrl);
      }
    }
    unsubNav = subscribeNav({
      getSessionId: () => session?.sessionId,
      getProxyOrigin: () => {
        try { return session ? new URL(session.proxyUrl).origin : undefined; } catch { return undefined; }
      },
      getSource: () => iframeEl?.contentWindow,
      onNav,
    });
    unsubReload = onBrowserReloadRequest(tabId, () => onReload());
  });

  // Penangguhan iframe untuk tab tidak terlihat (kecuali terkunci).
  $effect(() => {
    const v = visible;
    const l = locked;
    if (shouldSuspend(v, l)) {
      suspendTimer ??= setTimeout(() => {
        suspendTimer = undefined;
        if (destroyed || !shouldSuspend(visible, locked)) return;
        seq++;
        clearLoadTimer();
        loading = false;
        suspended = true;
        src = 'about:blank';
      }, 150);
    } else {
      clearTimeout(suspendTimer);
      suspendTimer = undefined;
      untrack(() => {
        if (suspended && currentUrl) void load(currentUrl);
      });
    }
    return () => {
      clearTimeout(suspendTimer);
      suspendTimer = undefined;
    };
  });

  onDestroy(() => {
    destroyed = true;
    seq++;
    clearLoadTimer();
    clearTimeout(suspendTimer);
    flushPersist();
    unsubNav?.();
    unsubReload?.();
    // Tunda satu tick: pindah pane/drag bisa memasang ulang tab; lepas sesi hanya bila tab hilang dari layout.
    setTimeout(() => {
      if (findTab(get(layout), (t) => t.id === tabId)) return;
      void releaseSession(tabId);
      dropHistory(tabId);
    }, 0);
  });
</script>

{#snippet frame()}
  {#if src}
    {#key reloadKey}
      <iframe bind:this={iframeEl} class="frame" title="Browser" {src}
        sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-modals"
        referrerpolicy="no-referrer" onload={onFrameLoad}></iframe>
    {/key}
  {:else if loading}<div class="hint">Memuat...</div>
  {:else if !currentUrl}<div class="hint">Masukkan URL pada address bar lalu tekan Enter.</div>{/if}
{/snippet}

{#snippet registeredToolbar()}
  {#if $browserExtensions.toolbarExtra}{@const C = $browserExtensions.toolbarExtra}<C {pane} {paneId} />{/if}
  {#each $browserExtensions.toolbarExtras as X}<X {pane} {paneId} />{/each}
{/snippet}

<div class="browser-tab" hidden={!visible} bind:this={rootEl}>
  <NavBar {tabId} url={currentUrl} {loading} {error}
    canBack={canBack($hist)} canForward={canForward($hist)} {locked}
    {onBack} {onForward} {onReload} {onStop} {onNavigate}
    {onOpenExternal} {onToggleLock} {onRetry} extra={toolbarExtra ?? (($browserExtensions.toolbarExtra || $browserExtensions.toolbarExtras.length) ? registeredToolbar : undefined)} />
  <div class="viewport">
    {#if viewportWrapper}{@render viewportWrapper(frame)}
    {:else if $browserExtensions.viewportWrapper}{@const W = $browserExtensions.viewportWrapper}<W {pane} {paneId}>{@render frame()}</W>
    {:else}{@render frame()}{/if}
  </div>
  {#each $browserExtensions.belowViewport as B}<B {pane} {paneId} />{/each}
</div>

<style>
  .browser-tab { display: flex; flex-direction: column; height: 100%; min-height: 0; color: var(--fg, #ddd); }
  .browser-tab[hidden] { display: none; }
  .viewport { flex: 1; min-height: 0; position: relative; }
  .frame { width: 100%; height: 100%; border: 0; background: #fff; display: block; }
  .hint { padding: 12px; color: var(--fg-muted, #888); font-size: 14px; }
</style>
