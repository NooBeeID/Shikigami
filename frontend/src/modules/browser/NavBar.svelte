<script lang="ts">
  import type { Snippet } from 'svelte';
  import { normalizeUrl } from './tabs';

  let {
    tabId, url, loading, error, canBack, canForward, locked,
    onBack, onForward, onReload, onStop, onNavigate, onOpenExternal, onToggleLock, onRetry, extra,
  }: {
    tabId: string; url: string; loading: boolean; error: string | null;
    canBack: boolean; canForward: boolean; locked: boolean;
    onBack(): void; onForward(): void; onReload(): void; onStop(): void;
    onNavigate(url: string): void;
    onOpenExternal(): void; onToggleLock(): void; onRetry(): void;
    extra?: Snippet;
  } = $props();

  let value = $state(url);
  let focused = $state(false);
  let inlineError = $state<string | null>(null);

  $effect(() => {
    const u = url;
    if (!focused) value = u;
  });

  function submit(input: HTMLInputElement) {
    const n = normalizeUrl(value);
    if (n === null) {
      inlineError = 'URL tidak valid';
      return;
    }
    inlineError = null;
    value = n;
    onNavigate(n);
    input.blur();
  }

  function onKeydown(e: KeyboardEvent) {
    const input = e.currentTarget as HTMLInputElement;
    if (e.key === 'Enter') {
      e.preventDefault();
      submit(input);
    } else if (e.key === 'Escape') {
      value = url;
      inlineError = null;
      input.blur();
    }
  }
</script>

<div class="navbar" data-tab-id={tabId}>
  <div class="toolbar">
    <button type="button" class="icon" disabled={!canBack} aria-label="Kembali" title="Kembali" onclick={onBack}>
      <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.3" aria-hidden="true"><path d="M12 7H2M6 3L2 7l4 4" /></svg>
    </button>
    <button type="button" class="icon" disabled={!canForward} aria-label="Maju" title="Maju" onclick={onForward}>
      <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.3" aria-hidden="true"><path d="M2 7h10M8 3l4 4-4 4" /></svg>
    </button>
    {#if loading}
      <button type="button" class="icon" aria-label="Hentikan" title="Hentikan" onclick={onStop}>
        <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.3" aria-hidden="true"><path d="M3 3l8 8M11 3l-8 8" /></svg>
      </button>
    {:else}
      <button type="button" class="icon" aria-label="Muat ulang" title="Muat ulang" onclick={onReload}>
        <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.3" aria-hidden="true"><path d="M12 7a5 5 0 1 1-1.6-3.7M12 2v3H9" /></svg>
      </button>
    {/if}
    <input
      class="address"
      type="text"
      bind:value
      aria-invalid={inlineError ? 'true' : undefined}
      aria-label="Alamat"
      placeholder="http://localhost:5173"
      spellcheck="false"
      autocomplete="off"
      onfocus={(e) => { focused = true; (e.currentTarget as HTMLInputElement).select(); }}
      onblur={() => { focused = false; inlineError = null; value = url; }}
      oninput={() => { inlineError = null; }}
      onkeydown={onKeydown}
    />
    <button type="button" class="icon" aria-label="Buka di browser sistem" title="Buka di browser sistem" onclick={onOpenExternal}>
      <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.3" aria-hidden="true"><path d="M6 3H3v8h8V8M8 2h4v4M12 2L7 7" /></svg>
    </button>
    <button
      type="button"
      class="icon"
      class:active={locked}
      aria-label={locked ? 'Buka kunci tab' : 'Kunci tab'}
      title={locked ? 'Buka kunci tab' : 'Kunci tab'}
      aria-pressed={locked}
      onclick={onToggleLock}
    >
      <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.3" aria-hidden="true">
        <rect x="2.5" y="6.5" width="9" height="5.5" rx="1" />
        {#if locked}<path d="M4.5 6.5V4.5a2.5 2.5 0 0 1 5 0v2" />{:else}<path d="M4.5 6.5V4.5a2.5 2.5 0 0 1 4.8-1" />{/if}
      </svg>
    </button>
    {@render extra?.()}
  </div>
  {#if loading}<div class="progress" role="progressbar" aria-label="Memuat"></div>{/if}
  {#if inlineError}<div class="inline-error" role="alert">{inlineError}</div>{/if}
  {#if error}<div class="error" role="alert"><span>{error}</span><button type="button" class="retry" onclick={onRetry}>Coba lagi</button></div>{/if}
</div>

<style>
  .navbar { flex: none; }
  .toolbar {
    flex: none; display: flex; flex-wrap: wrap; gap: 6px; align-items: center; padding: 6px 8px;
    border-bottom: 1px solid var(--border, #333); background: var(--bg-elev, #222);
  }
  .address {
    flex: 1 1 220px; min-width: 160px; font-family: monospace; font-size: 13px;
    padding: 4px 8px; border: 1px solid var(--border, #333); border-radius: 4px;
    background: var(--bg, #181818); color: var(--fg, #ddd);
  }
  .address[aria-invalid='true'] { border-color: var(--danger, #e49a9a); }
  .icon {
    flex: none; width: 26px; height: 26px; display: inline-flex; align-items: center; justify-content: center;
    padding: 0; border: none; border-radius: 4px; background: transparent; color: var(--fg-muted, #aaa); cursor: pointer;
  }
  .icon:hover:not(:disabled) { background: var(--bg-hover, #2c2c2c); color: var(--fg, #ddd); }
  .icon:disabled { opacity: 0.4; cursor: default; }
  .icon.active { color: var(--accent, #6aa8e8); }
  .icon:focus-visible, .address:focus-visible, .retry:focus-visible { outline: 2px solid var(--accent, #6aa8e8); outline-offset: 1px; }
  .progress { position: relative; height: 2px; overflow: hidden; background: transparent; }
  .progress::before {
    content: ''; position: absolute; top: 0; bottom: 0; left: 0; width: 40%;
    background: var(--accent, #6aa8e8); animation: slide 1.1s ease-in-out infinite;
  }
  @keyframes slide { from { transform: translateX(-100%); } to { transform: translateX(250%); } }
  @media (prefers-reduced-motion: reduce) {
    .progress::before { animation: none; width: 100%; }
  }
  .inline-error, .error {
    padding: 4px 8px; font-size: 12px; color: var(--danger, #e49a9a); overflow-wrap: anywhere;
  }
  .error { display: flex; gap: 8px; align-items: center; justify-content: space-between; }
  .retry {
    flex: none; padding: 2px 8px; border: 1px solid var(--border, #333); border-radius: 4px;
    background: transparent; color: var(--fg, #ddd); cursor: pointer;
  }
  .retry:hover { background: var(--bg-hover, #2c2c2c); }
</style>
