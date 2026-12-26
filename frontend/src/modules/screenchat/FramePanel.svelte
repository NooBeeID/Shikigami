<script lang="ts">
  import { frameURL } from './frame';

  interface Props {
    frame: string | null;
    pending: boolean; // true: frame akan ikut terkirim; false: frame pertanyaan terdahulu
    hasSource: boolean;
    onRecapture: () => void;
    onDiscard: () => void;
  }
  let { frame, pending, hasSource, onRecapture, onDiscard }: Props = $props();
</script>

<div class="frame-panel">
  <div class="head">{frame ? (pending ? 'Akan ditanyakan' : 'Sudah ditanyakan') : 'Frame ditanyakan'}</div>
  <div class="stage">
    {#if frame}
      <img src={frameURL(frame)} alt="Frame yang ditanyakan" />
    {:else}
      <p>Tidak ada frame. Frame diambil saat kamu mulai mengetik.</p>
    {/if}
  </div>
  <div class="bar">
    <button type="button" disabled={!hasSource} onclick={onRecapture}>Ambil ulang</button>
    <button type="button" disabled={!frame || !pending} onclick={onDiscard}>Buang</button>
  </div>
</div>

<style>
  .frame-panel { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .head { padding: 4px 8px; font-size: 12px; color: var(--fg-muted, #888); }
  .stage { flex: 1; min-height: 0; display: flex; align-items: center; justify-content: center; }
  img { width: 100%; height: 100%; object-fit: contain; }
  p { color: var(--fg-muted, #888); padding: 12px; text-align: center; }
  .bar { display: flex; gap: 8px; padding: 6px 8px; border-top: 1px solid var(--border, #444); }
</style>
