<script lang="ts">
  import { approvals, startVault } from './store';
  import { VAULT_NAME } from './names';
  import { vaultRespond } from './client';

  startVault();

  let busy = $state(false);
  const current = $derived($approvals[0] ?? null);

  async function answer(allow: boolean) {
    if (!current || busy) return;
    busy = true;
    try {
      await vaultRespond(current.id, allow);
    } catch {
      // sudah kedaluwarsa/terjawab; daftar disegarkan lewat event
    } finally {
      approvals.update((l) => l.filter((x) => x.id !== current.id));
      busy = false;
    }
  }
</script>

{#if current}
  <div class="ov" role="presentation">
    <div class="dlg" role="alertdialog" aria-modal="true" aria-label={`Persetujuan ${VAULT_NAME}`}>
      <h3>Agent meminta akses {VAULT_NAME}</h3>
      <p>
        Sesi <code>{current.sessionId.slice(0, 8)}</code> ingin
        {#if current.action === 'get'}membaca <b>nilai mentah</b> dari{:else}menjalankan perintah memakai{/if}
        entry <b>{current.entry}</b>.
      </p>
      {#if current.action === 'get'}
        <p class="note">Nilainya akan masuk ke percakapan agent dan bisa terkirim ke provider LLM.</p>
      {/if}
      {#if $approvals.length > 1}<p class="note">+{$approvals.length - 1} permintaan lain menunggu.</p>{/if}
      <div class="row">
        <button type="button" disabled={busy} onclick={() => answer(false)}>Tolak</button>
        <button type="button" class="primary" disabled={busy} onclick={() => answer(true)}>Izinkan sekali</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .ov { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.5); display: flex; align-items: center; justify-content: center; z-index: 2000; }
  .dlg { background: var(--bg-elev, var(--bg)); color: var(--fg); border: 1px solid var(--border); border-radius: 8px; padding: 16px 18px; max-width: 380px; }
  h3 { margin: 0 0 8px; font-size: 14px; }
  p { margin: 0 0 8px; font-size: 13px; }
  .note { color: var(--fg-muted); font-size: 12px; }
  .row { display: flex; justify-content: flex-end; gap: 8px; margin-top: 10px; }
  .primary { background: var(--accent); border-color: var(--accent); color: #fff; }
</style>
