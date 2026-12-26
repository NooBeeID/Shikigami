<script lang="ts">
  import { onDestroy } from 'svelte';
  import { keepPlaying } from './frame';

  // onVideo: elemen video saat ada sumber aktif, null saat tidak ada.
  let { onVideo, visible }: { onVideo: (el: HTMLVideoElement | null) => void; visible: boolean } = $props();

  let video: HTMLVideoElement | undefined = $state();
  let stream: MediaStream | null = $state(null);
  let error = $state('');
  let destroyed = false;

  function stop() {
    stream?.getTracks().forEach((t) => t.stop());
    stream = null;
    if (video) video.srcObject = null;
    onVideo(null);
  }

  async function pick() {
    error = '';
    try {
      const next = await navigator.mediaDevices.getDisplayMedia({ video: true, audio: false });
      // Tab bisa keburu ditutup saat pemilih masih terbuka.
      if (destroyed || !video) {
        next.getTracks().forEach((t) => t.stop());
        return;
      }
      stop();
      stream = next;
      video.srcObject = next;
      next.getVideoTracks()[0]?.addEventListener('ended', () => {
        if (stream === next) stop();
      });
      await video.play();
      onVideo(video);
    } catch (e) {
      // Pemilih dibatalkan pengguna: diam saja.
      if (e instanceof DOMException && e.name === 'NotAllowedError') return;
      error = 'Gagal membagikan layar: ' + (e instanceof Error ? e.message : String(e));
    }
  }

  $effect(() => {
    if (visible && stream && video) keepPlaying(video);
  });

  onDestroy(() => {
    destroyed = true;
    stop();
  });
</script>

<div class="video-panel">
  <div class="stage">
    <!-- svelte-ignore a11y_media_has_caption -->
    <video bind:this={video} muted playsinline class:off={!stream} onpause={(e) => keepPlaying(e.currentTarget)}></video>
    {#if !stream}
      <p>Pilih window atau layar yang mau ditanyakan.</p>
    {/if}
  </div>
  {#if error}<p class="error">{error}</p>{/if}
  <div class="bar">
    <button type="button" onclick={pick}>{stream ? 'Ganti' : 'Pilih layar'}</button>
    {#if stream}<button type="button" onclick={stop}>Berhenti</button>{/if}
  </div>
</div>

<style>
  .video-panel { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .stage { flex: 1; min-height: 0; display: flex; align-items: center; justify-content: center; background: #000; }
  video { width: 100%; height: 100%; object-fit: contain; }
  video.off { display: none; }
  .stage p { color: var(--fg-muted, #888); padding: 12px; text-align: center; }
  .error { color: var(--danger, #e5534b); padding: 4px 8px; margin: 0; }
  .bar { display: flex; gap: 8px; padding: 6px 8px; border-top: 1px solid var(--border, #444); }
</style>
