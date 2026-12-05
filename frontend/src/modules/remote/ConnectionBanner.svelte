<script lang="ts">
  import { hostState, connectHost } from './host';

  const st = $derived($hostState);
  const show = $derived(st.active !== '' && st.state !== 'connected');
  let busy = $state(false);

  async function toLocal() {
    busy = true;
    try {
      await connectHost('');
    } finally {
      busy = false;
    }
  }
</script>

{#if show}
  <div class="banner" role="status" aria-live="polite">
    <span class="msg">
      {#if st.state === 'connecting'}Menyambung ke <b>{st.active}</b>…{:else}Terputus dari <b>{st.active}</b> — mencoba menyambung ulang. Agen di server tetap berjalan.{/if}
      {#if st.error && st.state !== 'connecting'}<span class="why">({st.error})</span>{/if}
    </span>
    <button type="button" disabled={busy} onclick={toLocal}>Pindah ke Local</button>
  </div>
{/if}

<style>
  .banner {
    position: fixed; left: 50%; bottom: 36px; transform: translateX(-50%); z-index: 2000;
    display: flex; align-items: center; gap: 12px; max-width: min(720px, 92vw);
    padding: 8px 12px; background: var(--bg-elev, #24242a); color: var(--fg, inherit);
    border: 1px solid #e3b341; border-radius: 8px; box-shadow: 0 6px 20px rgba(0, 0, 0, 0.4); font-size: 13px;
  }
  .why { color: var(--fg-muted, #888); margin-left: 4px; }
  button { padding: 4px 10px; border-radius: 4px; border: 1px solid var(--border, #444); background: var(--bg-hover, #333); color: var(--fg, inherit); cursor: pointer; white-space: nowrap; }
  button:disabled { opacity: 0.5; }
</style>
