<script lang="ts">
  import { onDestroy } from 'svelte';
  import { subscribeOutput, base64ToBytes } from './terminal-client';
  import { openBrowserTab } from '../browser';
  import { createDevServerDetector, type DetectedUrl } from './devserver-detect';

  // Chip "Open in Browser": mendeteksi URL dev server lokal dari output sesi saat tab aktif.
  let { sessionId, active }: { sessionId: string; active: boolean } = $props();

  let offeredUrl = $state<string | null>(null);

  const detector = createDevServerDetector({
    onDetect: (url: DetectedUrl) => {
      offeredUrl = url;
    },
  });
  onDestroy(() => detector.dispose());

  $effect(() => {
    if (!active) return;
    const decoder = new TextDecoder('utf-8');
    const off = subscribeOutput(sessionId, (ev) => {
      detector.push(decoder.decode(base64ToBytes(ev.data), { stream: true }));
    });
    return () => off();
  });

  function openOffered() {
    const url = offeredUrl;
    if (!url) return;
    openBrowserTab(url);
    detector.dismiss(url);
    offeredUrl = null;
  }
  function closeOffered() {
    const url = offeredUrl;
    if (!url) return;
    detector.dismiss(url);
    offeredUrl = null;
  }
  function stop(e: PointerEvent) {
    e.stopPropagation();
  }
</script>

{#if active && offeredUrl}
  <div class="oib" onpointerdown={stop}>
    <button type="button" class="open" title={offeredUrl} onmousedown={(e) => e.preventDefault()} onclick={openOffered}>
      <span class="label">Open in Browser</span><span class="url">{offeredUrl}</span>
    </button>
    <button type="button" class="close" aria-label="Tutup saran Open in Browser" onmousedown={(e) => e.preventDefault()} onclick={closeOffered}>×</button>
  </div>
{/if}

<style>
  .oib { position: absolute; top: 6px; right: 44px; z-index: 34; display: flex; align-items: center; max-width: min(360px, calc(100% - 64px)); background: var(--bg-elev, #24242a); border: 1px solid var(--border, #35353d); border-radius: 6px; color: var(--fg, #e6e6ea); font-size: 12px; overflow: hidden; }
  button { font: inherit; color: inherit; background: transparent; border: 0; cursor: pointer; }
  button:hover { background: var(--bg-hover, #2f2f37); }
  .open { display: flex; gap: 6px; align-items: center; min-width: 0; padding: 4px 8px; }
  .label { flex: none; color: var(--accent, #5b94ff); }
  .url { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .close { flex: none; padding: 4px 8px; border-left: 1px solid var(--border, #35353d); }
</style>
