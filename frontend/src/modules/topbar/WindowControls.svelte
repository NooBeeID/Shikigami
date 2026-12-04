<script lang="ts">
  import { onMount } from 'svelte';

  // Tombol jendela untuk window tanpa bingkai (Windows). Memakai runtime Wails.
  const rt = () => (window as any).runtime;
  let maximised = $state(false);

  async function sync() {
    try { maximised = !!(await rt()?.WindowIsMaximised?.()); } catch { /* di luar Wails */ }
  }
  onMount(() => {
    void sync();
    window.addEventListener('resize', sync);
    return () => window.removeEventListener('resize', sync);
  });

  const minimise = () => rt()?.WindowMinimise?.();
  const toggle = () => { rt()?.WindowToggleMaximise?.(); setTimeout(sync, 150); };
  const close = () => rt()?.Quit?.();
</script>

<div class="wc">
  <button type="button" aria-label="Minimize" onclick={minimise}>
    <svg width="10" height="10" viewBox="0 0 10 10"><path d="M0 5h10" stroke="currentColor" stroke-width="1" /></svg>
  </button>
  <button type="button" aria-label={maximised ? 'Restore' : 'Maximize'} onclick={toggle}>
    {#if maximised}
      <svg width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1">
        <rect x="0.5" y="2.5" width="7" height="7" /><path d="M2.5 2.5v-2h7v7h-2" />
      </svg>
    {:else}
      <svg width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1">
        <rect x="0.5" y="0.5" width="9" height="9" />
      </svg>
    {/if}
  </button>
  <button type="button" class="close" aria-label="Close" onclick={close}>
    <svg width="10" height="10" viewBox="0 0 10 10"><path d="M0 0l10 10M10 0L0 10" stroke="currentColor" stroke-width="1" /></svg>
  </button>
</div>

<style>
  .wc { --wails-draggable: no-drag; display: flex; align-self: stretch; margin-left: 6px; }
  button {
    --wails-draggable: no-drag;
    width: 46px;
    display: grid;
    place-items: center;
    border: 0;
    background: transparent;
    color: var(--fg-muted, #9a9aa3);
    cursor: default;
  }
  button:hover { background: rgba(255, 255, 255, 0.08); color: var(--fg, #eee); }
  button.close:hover { background: #e81123; color: #fff; }
</style>
