<script lang="ts">
  import { webState, webLogout } from '../../lib/web';

  const show = $derived($webState === 'closed' || $webState === 'connecting');
  const dropped = $derived($webState === 'closed');
</script>

{#if show}
  <div class="banner" role="status" aria-live="polite">
    <span>{dropped ? 'Terputus dari server — mencoba menyambung ulang. Sesi di server tetap berjalan.' : 'Menyambung ke server…'}</span>
    <button type="button" onclick={() => void webLogout()}>Keluar</button>
  </div>
{/if}

<style>
  .banner {
    position: fixed; left: 50%; bottom: 36px; transform: translateX(-50%); z-index: 2000;
    display: flex; align-items: center; gap: 12px; max-width: min(720px, 92vw);
    padding: 8px 12px; background: var(--bg-elev, #24242a); color: var(--fg, inherit);
    border: 1px solid #e3b341; border-radius: 8px; box-shadow: 0 6px 20px rgba(0, 0, 0, 0.4); font-size: 13px;
  }
  button { padding: 4px 10px; border-radius: 4px; border: 1px solid var(--border, #444); background: var(--bg-hover, #333); color: var(--fg, inherit); cursor: pointer; white-space: nowrap; }
</style>
