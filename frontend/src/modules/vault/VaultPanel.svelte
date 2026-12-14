<script lang="ts">
  import { vaultEntries, vaultError, vaultInfo, startVault, loadVault } from './store';
  import { activeWorkspaceId } from '../../lib/stores';
  import { VAULT_NAME, VAULT_SUBTITLE } from './names';
  import { errMsg, vaultAudit, vaultDelete, type VaultAudit, type VaultEntry } from './client';
  import VaultEntryForm from './VaultEntryForm.svelte';

  startVault();

  let form = $state<{ open: boolean; editing: VaultEntry | null }>({ open: false, editing: null });
  let confirmDel = $state<VaultEntry | null>(null);
  let deleting = $state(false);
  let panelError = $state<string | null>(null);
  let showAudit = $state(false);
  let audit = $state<VaultAudit[]>([]);
  let copied = $state<string | null>(null);

  async function loadAudit() {
    const ws = $activeWorkspaceId;
    if (!ws) return;
    try {
      audit = (await vaultAudit(ws, 50)).slice().reverse();
    } catch (e) {
      panelError = errMsg(e);
    }
  }

  async function toggleAudit() {
    showAudit = !showAudit;
    if (showAudit) await loadAudit();
  }

  async function doDelete() {
    const ws = $activeWorkspaceId;
    if (!confirmDel || !ws || deleting) return;
    deleting = true;
    try {
      await vaultDelete(ws, confirmDel.id);
      await loadVault();
    } catch (e) {
      panelError = errMsg(e);
    } finally {
      deleting = false;
      confirmDel = null;
    }
  }

  async function copyRef(e: VaultEntry) {
    // Yang disalin hanya rujukan teks @Kekkai/nama, bukan nilainya.
    const ref = `@${VAULT_NAME}/${e.name}`;
    try {
      await navigator.clipboard.writeText(ref);
      copied = e.id;
      setTimeout(() => { if (copied === e.id) copied = null; }, 1500);
    } catch {
      panelError = 'Gagal menyalin ke clipboard';
    }
  }
</script>

<section class="vault sb-panel" aria-label={VAULT_NAME}>
  <div class="sb-head">
    <span class="sb-title">{VAULT_NAME} <span class="sub">{VAULT_SUBTITLE}</span></span>
    <span class="sb-actions">
      <button class="sb-icon" type="button" title="Riwayat akses" aria-label="Riwayat akses" onclick={toggleAudit}>&#9776;</button>
      <button class="sb-icon" type="button" title="Entry baru" aria-label="Entry baru" disabled={!$activeWorkspaceId} onclick={() => (form = { open: true, editing: null })}>+</button>
    </span>
  </div>
  <div class="sb-scroll">
    {#if $vaultInfo && !$vaultInfo.strong}
      <div class="sb-err" role="alert">Enkripsi lemah ({$vaultInfo.encryption}): kunci disimpan sebagai berkas di perangkat ini.</div>
    {/if}
    {#if $vaultError}<div class="sb-err" role="alert">{$vaultError}</div>{/if}
    {#if panelError}<div class="sb-err" role="alert">{panelError}</div>{/if}
    {#if !$activeWorkspaceId}
      <p class="sb-empty">Pilih workspace untuk melihat {VAULT_NAME}.</p>
    {:else if $vaultEntries.length === 0 && !$vaultError}
      <p class="sb-empty">Belum ada credentials. Simpan di sini, lalu rujuk dari agent dengan <code>@{VAULT_NAME}/nama</code> (atau <code>@{VAULT_SUBTITLE}/nama</code>).</p>
      <div class="empty-act"><button type="button" class="sb-btn primary" onclick={() => (form = { open: true, editing: null })}>Entry baru</button></div>
    {/if}
    {#each $vaultEntries as e (e.id)}
      <div class="entry">
        <div class="head">
          <button type="button" class="name" title={`Salin rujukan @${VAULT_NAME}/${e.name}`} onclick={() => copyRef(e)}>
            <span class="kind">{e.kind}</span>
            <span class="txt">{e.name}</span>
            {#if copied === e.id}<span class="ok">tersalin</span>{/if}
          </button>
          <span class="acts">
            <button type="button" class="mini" title="Ubah" aria-label="Ubah" onclick={() => (form = { open: true, editing: e })}>&#9998;</button>
            <button type="button" class="mini danger" title="Hapus" aria-label="Hapus" onclick={() => (confirmDel = e)}>&#10005;</button>
          </span>
        </div>
        {#if e.description}<div class="desc">{e.description}</div>{/if}
        <div class="meta">
          {#each e.fields as f (f.name)}<span class="chip" class:empty={!f.hasValue} title={f.hasValue ? 'terisi' : 'kosong'}>{f.name}{f.hasValue ? '' : ' (kosong)'}</span>{/each}
          {#if e.requireConfirm}<span class="chip lock" title="vault_get minta persetujuan">konfirmasi</span>{/if}
        </div>
      </div>
    {/each}
    {#if showAudit}
      <div class="audit">
        <div class="audit-h">Riwayat akses (tanpa nilai) <button type="button" class="link" onclick={loadAudit}>segarkan</button></div>
        {#each audit as a, i (i)}
          <div class="aud" class:bad={a.result !== 'ok'}>
            <span>{new Date(a.ts).toLocaleTimeString()}</span>
            <span>{a.actor.startsWith('agent:') ? 'agent' : a.actor}</span>
            <span>{a.action}</span>
            <span class="en">{a.entry}</span>
            <span>{a.result}</span>
          </div>
        {:else}
          <p class="sb-empty">Belum ada aktivitas.</p>
        {/each}
      </div>
    {/if}
  </div>
</section>

<VaultEntryForm open={form.open} editing={form.editing} onclose={() => (form = { open: false, editing: null })} />

{#if confirmDel}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="ov" onpointerdown={(e) => { if (e.target === e.currentTarget) confirmDel = null; }} onkeydown={(e) => { if (e.key === 'Escape') confirmDel = null; }}>
    <div class="confirm" role="alertdialog" aria-modal="true" aria-label="Hapus entry" tabindex="-1">
      <p>Hapus <b>{confirmDel.name}</b>? Nilai terenkripsinya ikut terhapus dan tidak bisa dikembalikan.</p>
      <div class="row">
        <button type="button" onclick={() => (confirmDel = null)}>Batal</button>
        <button type="button" class="danger" disabled={deleting} onclick={doDelete}>{deleting ? 'Menghapus...' : 'Hapus'}</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .vault { color: var(--fg); }
  .sub { color: var(--fg-muted); font-weight: 400; font-size: 11px; margin-left: 4px; }
  .empty-act { padding: 0 12px; }
  .entry { padding: 6px 10px; border-bottom: 1px solid var(--border); }
  .head { display: flex; align-items: center; gap: 4px; }
  .name { flex: 1; min-width: 0; display: flex; gap: 6px; align-items: center; background: transparent; border: 0; color: var(--fg); cursor: pointer; text-align: left; padding: 0; font: inherit; }
  .txt { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
  .kind { font-size: 10px; padding: 0 5px; border: 1px solid var(--border); border-radius: 8px; color: var(--fg-muted); }
  .ok { font-size: 11px; color: var(--ok); }
  .acts { display: flex; gap: 2px; }
  .mini { border: 0; background: transparent; color: var(--fg-muted); cursor: pointer; padding: 2px 4px; }
  .mini:hover { color: var(--fg); }
  .mini.danger:hover { color: var(--danger); }
  .desc { font-size: 12px; color: var(--fg-muted); margin: 2px 0; }
  .meta { display: flex; gap: 4px; flex-wrap: wrap; }
  .chip { font-size: 11px; padding: 0 6px; border-radius: 8px; background: var(--bg-hover); color: var(--fg-muted); }
  .chip.empty { color: var(--danger); }
  .chip.lock { color: var(--accent); }
  .audit { padding: 8px 10px; }
  .audit-h { font-size: 11px; color: var(--fg-muted); margin-bottom: 4px; }
  .aud { display: flex; gap: 8px; font-size: 11.5px; color: var(--fg-muted); }
  .aud.bad { color: var(--danger); }
  .aud .en { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .link { border: 0; background: transparent; color: var(--accent); cursor: pointer; font-size: 11px; }
  .ov { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.45); display: flex; align-items: center; justify-content: center; z-index: 1000; }
  .confirm { background: var(--bg-elev, var(--bg)); border: 1px solid var(--border); border-radius: 8px; padding: 14px 16px; max-width: 360px; }
  .confirm p { margin: 0 0 12px; font-size: 13px; }
  .confirm .row { display: flex; justify-content: flex-end; gap: 8px; }
  .danger { color: var(--danger); }
  code { font-size: 11.5px; }
</style>
