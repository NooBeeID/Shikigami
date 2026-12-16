<script lang="ts">
  import Modal from '../settings/Modal.svelte';
  import { DEFAULT_PORT, KIND_LABEL, errMsg, testConnection, upsertConnection, type ConnInput, type DbConn, type DbKind, type TestResult } from './client';
  import { loadConnections } from './store';

  let { open, editing = null, onclose }: { open: boolean; editing?: DbConn | null; onclose: () => void } = $props();

  const KINDS: DbKind[] = ['postgres', 'mysql', 'mariadb', 'tidb', 'cockroachdb', 'sqlserver', 'oracle', 'sqlite', 'mongodb', 'redis'];

  let name = $state('');
  let kind = $state<DbKind>('postgres');
  let host = $state('localhost');
  let port = $state('');
  let user = $state('');
  let password = $state('');
  let database = $state('');
  let tls = $state(false);
  let skipVerify = $state(false);
  let uri = $state('');
  let readOnly = $state(true);
  let rowLimit = $state('500');
  let timeoutSec = $state('30');
  let clearPassword = $state(false);
  let clearUri = $state(false);

  let testing = $state(false);
  let testRes = $state<TestResult | null>(null);
  let saving = $state(false);
  let formError = $state<string | null>(null);

  const isFile = $derived(kind === 'sqlite');
  const supportsUri = $derived(kind === 'mongodb' || kind === 'redis');
  const useUri = $derived(supportsUri && (uri.trim() !== '' || (editing?.hasUri && !clearUri)));

  // Isi ulang form tiap dialog dibuka.
  $effect(() => {
    if (!open) return;
    const c = editing;
    name = c?.name ?? '';
    kind = c?.kind ?? 'postgres';
    host = c?.host ?? 'localhost';
    port = c?.port ? String(c.port) : '';
    user = c?.user ?? '';
    password = '';
    database = c?.database ?? '';
    tls = c?.tls ?? false;
    skipVerify = c?.tlsSkipVerify ?? false;
    uri = '';
    readOnly = c?.readOnly ?? true;
    rowLimit = String(c?.rowLimit ?? 500);
    timeoutSec = String(c?.timeoutSec ?? 30);
    clearPassword = false;
    clearUri = false;
    testRes = null;
    formError = null;
  });

  function input(): ConnInput {
    return {
      id: editing?.id,
      name: name.trim(),
      kind,
      host: host.trim(),
      port: String(port ?? '').trim() ? Number(port) : 0, // input type=number mengisi angka, bukan string
      user: user.trim(),
      password,
      database: database.trim(),
      tls,
      tlsSkipVerify: skipVerify,
      uri: uri.trim(),
      readOnly,
      rowLimit: Number(rowLimit) || 0,
      timeoutSec: Number(timeoutSec) || 0,
      clearPassword,
      clearUri,
    };
  }

  async function test() {
    if (testing) return;
    testing = true;
    testRes = null;
    try {
      testRes = await testConnection(input());
    } catch (e) {
      testRes = { ok: false, message: errMsg(e), latencyMs: 0 };
    } finally {
      testing = false;
    }
  }

  async function submit(e: Event) {
    e.preventDefault();
    if (saving) return;
    saving = true;
    formError = null;
    try {
      await upsertConnection(input());
      await loadConnections();
      onclose();
    } catch (err) {
      formError = errMsg(err);
    } finally {
      saving = false;
    }
  }

  const dbLabel = $derived(kind === 'redis' ? 'Indeks DB' : kind === 'mongodb' ? 'Database bawaan' : kind === 'oracle' ? 'Service name (atau sid:NAMA)' : kind === 'sqlite' ? 'Path file database' : 'Database');
  const dbHint = $derived(kind === 'redis' ? '0' : kind === 'postgres' ? 'postgres' : kind === 'sqlserver' ? 'master' : kind === 'oracle' ? 'XEPDB1' : kind === 'sqlite' ? 'C:\\data\\app.db atau /home/me/app.db' : kind === 'cockroachdb' ? 'defaultdb' : '');
</script>

<Modal {open} {onclose} title={editing ? 'Ubah koneksi' : 'Koneksi baru'}>
  <form class="form" onsubmit={submit}>
    <div class="scroll">
      <label class="f">
        <span>Nama</span>
        <input type="text" bind:value={name} placeholder="mis. Postgres lokal" maxlength="60" required />
      </label>
      <label class="f">
        <span>Jenis</span>
        <select bind:value={kind} disabled={!!editing}>
          {#each KINDS as k (k)}<option value={k}>{KIND_LABEL[k]}</option>{/each}
        </select>
      </label>

      {#if supportsUri}
        <label class="f">
          <span>URI (opsional)</span>
          <input
            type="password"
            bind:value={uri}
            autocomplete="off"
            spellcheck="false"
            placeholder={editing?.hasUri ? `tersimpan: ${editing.uriPreview ?? ''} (kosongkan untuk mempertahankan)` : kind === 'redis' ? 'redis://user:pass@host:6379/0' : 'mongodb://user:pass@host:27017/db'}
          />
        </label>
        {#if editing?.hasUri}
          <label class="chk"><input type="checkbox" bind:checked={clearUri} /> Hapus URI tersimpan</label>
        {/if}
        {#if useUri}<p class="note">Saat URI dipakai, host, port, user, dan password di bawah diabaikan.</p>{/if}
      {/if}

      {#if !isFile}
      <div class="grid">
        <label class="f grow">
          <span>Host</span>
          <input type="text" bind:value={host} placeholder="localhost" disabled={useUri} spellcheck="false" />
        </label>
        <label class="f port">
          <span>Port</span>
          <input type="number" bind:value={port} placeholder={String(DEFAULT_PORT[kind])} min="1" max="65535" disabled={useUri} />
        </label>
      </div>
      <div class="grid">
        <label class="f grow">
          <span>User</span>
          <input type="text" bind:value={user} autocomplete="off" disabled={useUri} spellcheck="false" />
        </label>
        <label class="f grow">
          <span>Password</span>
          <input
            type="password"
            bind:value={password}
            autocomplete="new-password"
            disabled={useUri}
            placeholder={editing?.hasPassword && !clearPassword ? '••••••• (tersimpan; kosongkan untuk mempertahankan)' : ''}
          />
        </label>
      </div>
      {#if editing?.hasPassword}
        <label class="chk"><input type="checkbox" bind:checked={clearPassword} disabled={useUri} /> Hapus password tersimpan</label>
      {/if}
      {/if}
      <label class="f">
        <span>{dbLabel}</span>
        <input type="text" bind:value={database} placeholder={dbHint} spellcheck="false" />
      </label>

      {#if !isFile}<label class="chk"><input type="checkbox" bind:checked={tls} /> Gunakan TLS/SSL</label>{/if}
      {#if !isFile && (tls || (supportsUri && uri.startsWith('rediss')))}
        <label class="chk sub"><input type="checkbox" bind:checked={skipVerify} /> Lewati verifikasi sertifikat (self-signed)</label>
      {/if}

      {#if (kind === 'sqlserver' || kind === 'tidb') && readOnly}
        <p class="note">{KIND_LABEL[kind]} tidak punya transaksi read-only yang ditegakkan server, jadi read-only dijaga lewat pemeriksaan teks query. Untuk jaminan penuh, pakai login dengan hak baca saja.</p>
      {/if}
      <fieldset class="safety">
        <legend>Keamanan dan batas</legend>
        <label class="chk"><input type="checkbox" bind:checked={readOnly} /> Mode read-only (disarankan)</label>
        {#if !readOnly}
          <p class="warn" role="alert">Read-only mati: query tulis/ubah/hapus akan dijalankan sungguhan pada database ini.</p>
        {/if}
        <div class="grid">
          <label class="f grow">
            <span>Batas baris hasil</span>
            <input type="number" bind:value={rowLimit} min="1" max="10000" />
          </label>
          <label class="f grow">
            <span>Timeout query (dtk)</span>
            <input type="number" bind:value={timeoutSec} min="1" max="600" />
          </label>
        </div>
      </fieldset>

      {#if testRes}
        <div class="test" class:ok={testRes.ok} class:bad={!testRes.ok} role="status">
          <b>{testRes.ok ? 'Berhasil' : 'Gagal'}</b>
          <span>{testRes.ok ? testRes.info || testRes.message : testRes.message}</span>
          {#if testRes.latencyMs}<span class="lat">{testRes.latencyMs} ms</span>{/if}
        </div>
      {/if}
      {#if formError}<div class="test bad" role="alert">{formError}</div>{/if}
    </div>
    <footer>
      <button type="button" onclick={test} disabled={testing || saving}>{testing ? 'Menguji...' : 'Test connection'}</button>
      <span class="sp"></span>
      <button type="button" onclick={onclose}>Batal</button>
      <button type="submit" class="primary" disabled={saving || !name.trim()}>{saving ? 'Menyimpan...' : 'Simpan'}</button>
    </footer>
  </form>
</Modal>

<style>
  .form { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .scroll { flex: 1; min-height: 0; overflow: auto; padding: 12px 16px; display: flex; flex-direction: column; gap: 10px; }
  .f { display: flex; flex-direction: column; gap: 3px; font-size: 12px; color: var(--fg-muted); }
  .f input, .f select { font-size: 13px; }
  select { font: inherit; color: var(--fg); background: var(--bg); border: 1px solid var(--border); border-radius: 4px; padding: 6px 8px; }
  .grid { display: flex; gap: 10px; }
  .grow { flex: 1; min-width: 0; }
  .port { width: 110px; flex: none; }
  .chk { display: flex; align-items: center; gap: 8px; font-size: 13px; }
  .chk.sub { margin-left: 22px; }
  .note { margin: 0; font-size: 12px; color: var(--fg-muted); }
  .warn { margin: 0; font-size: 12px; color: var(--danger); }
  fieldset.safety { border: 1px solid var(--border); border-radius: 6px; padding: 8px 12px 10px; display: flex; flex-direction: column; gap: 8px; }
  legend { font-size: 11px; color: var(--fg-muted); padding: 0 4px; }
  .test { display: flex; gap: 8px; align-items: baseline; flex-wrap: wrap; padding: 8px 10px; border-radius: 6px; font-size: 12.5px; border: 1px solid var(--border); word-break: break-word; }
  .test.ok { color: var(--ok); border-color: color-mix(in srgb, var(--ok) 40%, var(--border)); }
  .test.bad { color: var(--danger); border-color: color-mix(in srgb, var(--danger) 40%, var(--border)); }
  .lat { margin-left: auto; color: var(--fg-muted); }
  footer { display: flex; align-items: center; gap: 8px; padding: 10px 16px; border-top: 1px solid var(--border); }
  .sp { flex: 1; }
  button.primary { background: var(--accent); border-color: var(--accent); color: #fff; }
  button.primary:hover:not(:disabled) { background: color-mix(in srgb, var(--accent) 85%, black); }
</style>
