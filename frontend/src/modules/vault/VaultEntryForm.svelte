<script lang="ts">
  import Modal from '../settings/Modal.svelte';
  import { activeWorkspaceId } from '../../lib/stores';
  import { get } from 'svelte/store';
  import { VAULT_ALIASES, VAULT_NAME } from './names';
  import { errMsg, vaultUpsert, type VaultEntry, type VaultInput } from './client';
  import { loadVault } from './store';

  let { open, editing = null, onclose }: { open: boolean; editing?: VaultEntry | null; onclose: () => void } = $props();

  interface Row { name: string; value: string; existing: boolean; hasValue: boolean; removed: boolean }

  const KINDS: VaultEntry['kind'][] = ['secret', 'password', 'token', 'env', 'note'];

  let name = $state('');
  let description = $state('');
  let kind = $state<VaultEntry['kind']>('secret');
  let requireConfirm = $state(true);
  let confirmRun = $state(false);
  // Nilai TIDAK PERNAH diisi dari server: row.value selalu mulai kosong.
  let rows = $state<Row[]>([]);
  let saving = $state(false);
  let formError = $state<string | null>(null);

  $effect(() => {
    if (!open) return;
    const e = editing;
    name = e?.name ?? '';
    description = e?.description ?? '';
    kind = e?.kind ?? 'secret';
    requireConfirm = e?.requireConfirm ?? true;
    confirmRun = e?.confirmRun ?? false;
    rows = e && e.fields.length
      ? e.fields.map((f) => ({ name: f.name, value: '', existing: true, hasValue: f.hasValue, removed: false }))
      : [{ name: 'value', value: '', existing: false, hasValue: false, removed: false }];
    formError = null;
    saving = false;
  });

  function addRow() {
    rows = [...rows, { name: '', value: '', existing: false, hasValue: false, removed: false }];
  }

  function dropRow(i: number) {
    const r = rows[i];
    if (r.existing) rows[i] = { ...r, removed: true, value: '' };
    else rows = rows.filter((_, j) => j !== i);
  }

  async function save() {
    if (saving) return;
    const ws = get(activeWorkspaceId);
    if (!ws) {
      formError = 'Pilih workspace dulu';
      return;
    }
    const fields: Record<string, string> = {};
    const removeFields: string[] = [];
    for (const r of rows) {
      const n = r.name.trim().toLowerCase();
      if (!n) continue;
      if (r.removed) removeFields.push(n);
      else fields[n] = r.value; // "" = pertahankan nilai tersimpan
    }
    const input: VaultInput = {
      id: editing?.id,
      name: name.trim(),
      description: description.trim(),
      kind,
      requireConfirm,
      confirmRun,
      fields,
      removeFields,
    };
    saving = true;
    formError = null;
    try {
      await vaultUpsert(ws, input);
      await loadVault();
      onclose();
    } catch (e) {
      formError = errMsg(e);
    } finally {
      saving = false;
      for (const r of rows) r.value = ''; // jangan biarkan nilai tertinggal di memori form
    }
  }
</script>

<Modal {open} {onclose} title={editing ? `Ubah ${editing.name}` : `Entry ${VAULT_NAME} baru`}>
  <form class="form" onsubmit={(e) => { e.preventDefault(); void save(); }} autocomplete="off">
    <div class="scroll">
      <label class="f">Nama
        <input bind:value={name} placeholder="mis. prod-db" required pattern="[a-zA-Z0-9][a-zA-Z0-9._\-]*" maxlength="64" />
        <span class="note">Dirujuk sebagai <code>@{VAULT_NAME}/{name.trim().toLowerCase() || 'nama'}</code> atau <code>@{VAULT_ALIASES[0][0].toUpperCase() + VAULT_ALIASES[0].slice(1)}/{name.trim().toLowerCase() || 'nama'}</code>.</span>
      </label>
      <label class="f">Deskripsi
        <input bind:value={description} maxlength="280" placeholder="Untuk apa credential ini" />
        <span class="note">Nama &amp; deskripsi ikut dikirim ke agent (dan provider LLM). Jangan taruh rahasia di sini.</span>
      </label>
      <label class="f">Jenis
        <select bind:value={kind}>{#each KINDS as k (k)}<option value={k}>{k}</option>{/each}</select>
      </label>

      <fieldset class="fields">
        <legend>Nilai (terenkripsi; tidak pernah ditampilkan kembali)</legend>
        {#each rows as r, i (i)}
          {#if !r.removed}
            <div class="row">
              <input class="fname" bind:value={r.name} placeholder="field" readonly={r.existing} aria-label="Nama field" />
              <input
                class="fval"
                type="password"
                autocomplete="new-password"
                bind:value={r.value}
                placeholder={r.existing && r.hasValue ? 'tersimpan — kosongkan agar tidak berubah' : 'nilai'}
                aria-label={`Nilai ${r.name || 'field'}`}
              />
              <button type="button" class="mini" title="Hapus field" aria-label="Hapus field" onclick={() => dropRow(i)}>&#10005;</button>
            </div>
          {/if}
        {/each}
        <button type="button" class="link" onclick={addRow}>+ field</button>
      </fieldset>

      <label class="chk"><input type="checkbox" bind:checked={requireConfirm} /> Minta persetujuan saat agent membaca nilai mentah (<code>vault_get</code>)</label>
      <label class="chk"><input type="checkbox" bind:checked={confirmRun} /> Minta persetujuan saat agent memakainya di perintah (<code>vault_run</code>)</label>
      {#if formError}<p class="warn" role="alert">{formError}</p>{/if}
    </div>
    <footer>
      <span class="sp"></span>
      <button type="button" onclick={onclose}>Batal</button>
      <button type="submit" class="primary" disabled={saving || !name.trim()}>{saving ? 'Menyimpan...' : 'Simpan'}</button>
    </footer>
  </form>
</Modal>

<style>
  .form { display: flex; flex-direction: column; min-height: 0; }
  .scroll { overflow: auto; padding: 12px 16px; display: flex; flex-direction: column; gap: 10px; }
  .f { display: flex; flex-direction: column; gap: 3px; font-size: 12px; color: var(--fg-muted); }
  .f input, select { font-size: 13px; }
  select { font: inherit; color: var(--fg); background: var(--bg); border: 1px solid var(--border); border-radius: 4px; padding: 6px 8px; }
  .note { font-size: 11.5px; color: var(--fg-muted); }
  .warn { margin: 0; font-size: 12px; color: var(--danger); }
  fieldset.fields { border: 1px solid var(--border); border-radius: 6px; padding: 8px 12px 10px; display: flex; flex-direction: column; gap: 6px; }
  legend { font-size: 11px; color: var(--fg-muted); padding: 0 4px; }
  .row { display: flex; gap: 6px; align-items: center; }
  .fname { width: 110px; flex: none; }
  .fval { flex: 1; min-width: 0; }
  .mini { border: 0; background: transparent; color: var(--fg-muted); cursor: pointer; }
  .link { align-self: flex-start; border: 0; background: transparent; color: var(--accent); cursor: pointer; padding: 0; font-size: 12px; }
  .chk { display: flex; align-items: center; gap: 8px; font-size: 12.5px; }
  footer { display: flex; align-items: center; gap: 8px; padding: 10px 16px; border-top: 1px solid var(--border); }
  .sp { flex: 1; }
  button.primary { background: var(--accent); border-color: var(--accent); color: #fff; }
  code { font-size: 11.5px; }
</style>
