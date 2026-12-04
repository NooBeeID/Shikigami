<script lang="ts">
  import { onMount, onDestroy } from 'svelte';
  import {
    hostState, hosts, refreshHosts, connectHost, installHost, removeHost, testHost, onInstallProgress,
    type RemoteHost,
  } from './host';
  import { hint } from '../../lib/platform';

  let name = $state('');
  let target = $state('');
  let port = $state('');
  let identity = $state('');
  let busy = $state(''); // '' | 'install' | 'test:<n>' | 'connect:<n>' | 'rm:<n>'
  let log = $state<string[]>([]);
  let error = $state('');
  let notice = $state('');
  let off: (() => void) | undefined;

  const st = $derived($hostState);
  const keyCmd = hint(
    'cat ~/.ssh/id_ed25519.pub | ssh user@host "mkdir -p ~/.ssh && cat >> ~/.ssh/authorized_keys"',
    'type $env:USERPROFILE\\.ssh\\id_ed25519.pub | ssh user@host "mkdir -p ~/.ssh && cat >> ~/.ssh/authorized_keys"',
  );

  onMount(() => {
    void refreshHosts().catch((e) => (error = String(e?.message ?? e)));
    off = onInstallProgress((n, line) => {
      if (n === name.trim()) log = [...log, line];
    });
  });
  onDestroy(() => off?.());

  function msg(e: unknown): string {
    return e instanceof Error ? e.message : String(e);
  }

  async function add(e: Event) {
    e.preventDefault();
    error = notice = '';
    log = [];
    const h: RemoteHost = { name: name.trim(), target: target.trim() };
    const p = parseInt(port, 10);
    if (p > 0) h.port = p;
    if (identity.trim()) h.identity = identity.trim();
    busy = 'install';
    try {
      const saved = await installHost(h);
      notice = `Server "${saved.name}" siap (${saved.os}/${saved.arch}).`;
      name = target = port = identity = '';
      await refreshHosts();
    } catch (err) {
      error = msg(err);
    } finally {
      busy = '';
    }
  }

  async function reinstall(h: RemoteHost) {
    error = notice = '';
    log = [];
    name = h.name; // agar progres terfilter ke host ini
    busy = 'install';
    try {
      await installHost(h, true);
      notice = `Daemon di "${h.name}" diperbarui.`;
      await refreshHosts();
    } catch (err) {
      error = msg(err);
    } finally {
      busy = '';
      name = '';
    }
  }

  async function test(h: RemoteHost) {
    error = notice = '';
    busy = 'test:' + h.name;
    try {
      const info = await testHost(h.name);
      notice = `"${h.name}" OK — daemon v${info.version ?? '?'}, pid ${info.pid ?? '?'}.`;
    } catch (err) {
      error = msg(err);
    } finally {
      busy = '';
    }
  }

  async function connect(h: RemoteHost) {
    error = notice = '';
    busy = 'connect:' + h.name;
    try {
      await connectHost(h.name);
    } catch (err) {
      error = msg(err);
      busy = '';
    }
  }

  async function remove(h: RemoteHost) {
    error = notice = '';
    busy = 'rm:' + h.name;
    try {
      await removeHost(h.name);
      await refreshHosts();
    } catch (err) {
      error = msg(err);
    } finally {
      busy = '';
    }
  }
</script>

<section>
  <h2>Remote (SSH)</h2>
  <p class="lead">
    Jalankan Claude dan agen di server/komputer lain; Shikigami di sini hanya menjadi tampilannya.
    File proyek tidak perlu ada di mesin ini. Otentikasi memakai SSH key — tidak ada port yang dibuka.
  </p>

  <div class="now">
    Terhubung ke: <b>{st.active === '' ? 'Local (mesin ini)' : st.active}</b>
    <span class="badge {st.state}">{st.state === 'connected' ? 'tersambung' : st.state === 'connecting' ? 'menyambung' : 'terputus'}</span>
  </div>

  <h3>Server</h3>
  {#if $hosts.length === 0}
    <p class="muted">Belum ada server. Tambahkan di bawah.</p>
  {:else}
    <ul class="hosts">
      {#each $hosts as h (h.name)}
        <li class:active={st.active === h.name}>
          <div class="info">
            <span class="hn">{h.name}</span>
            <span class="ht">{h.target}{h.port ? ':' + h.port : ''}</span>
            {#if h.os}<span class="tag">{h.os}/{h.arch}</span>{/if}
          </div>
          <div class="btns">
            {#if st.active === h.name}
              <span class="cur">aktif</span>
            {:else}
              <button type="button" class="primary" disabled={!!busy} onclick={() => connect(h)}>{busy === 'connect:' + h.name ? 'Menyambung…' : 'Connect'}</button>
            {/if}
            <button type="button" disabled={!!busy} onclick={() => test(h)}>{busy === 'test:' + h.name ? 'Menguji…' : 'Tes'}</button>
            <button type="button" disabled={!!busy} onclick={() => reinstall(h)} title="Pasang ulang/perbarui daemon di server">Perbarui</button>
            <button type="button" disabled={!!busy || st.active === h.name} onclick={() => remove(h)}>Hapus</button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}

  <h3>Tambah server</h3>
  <form onsubmit={add}>
    <label>Nama <input bind:value={name} placeholder="rumah" required pattern="[A-Za-z0-9][A-Za-z0-9._\-]*" maxlength="32" disabled={busy === 'install'} /></label>
    <label>Alamat SSH <input bind:value={target} placeholder="user@100.64.0.5 atau alias" required spellcheck="false" disabled={busy === 'install'} /></label>
    <label class="short">Port <input bind:value={port} inputmode="numeric" placeholder="22" disabled={busy === 'install'} /></label>
    <label><span>Private key <span class="opt">(opsional)</span></span> <input bind:value={identity} placeholder="kosong = key default / ssh-agent / ~/.ssh/config" spellcheck="false" disabled={busy === 'install'} /></label>
    <div class="row">
      <button type="submit" class="primary" disabled={busy === 'install'}>{busy === 'install' ? 'Memasang…' : 'Pasang & simpan'}</button>
    </div>
  </form>

  {#if log.length}
    <pre class="log" aria-live="polite">{log.join('\n')}</pre>
  {/if}
  {#if notice}<p class="ok" role="status">{notice}</p>{/if}
  {#if error}<p class="err" role="alert">{error}</p>{/if}

  <details class="help">
    <summary>Persiapan di server (sekali saja)</summary>
    <ol>
      <li>Aktifkan SSH server (<code>sshd</code>). Windows: fitur <i>OpenSSH Server</i>.</li>
      <li>Daftarkan public key mesin ini ke server, lalu pastikan <code>ssh user@host</code> masuk tanpa password:
        <pre>{keyCmd}</pre></li>
      <li>Beda jaringan? Pasang <b>Tailscale</b> di kedua mesin dan pakai alamat Tailscale server (tanpa port forward).</li>
      <li>Tombol <b>Pasang &amp; simpan</b> menyalin <code>shikigamid</code> ke <code>~/.shikigami/bin</code> di server dan memverifikasinya.</li>
    </ol>
    <p class="muted">Login <code>claude</code> dilakukan sekali langsung di server. Agen tetap berjalan bila koneksi putus.</p>
  </details>
</section>

<style>
  h2 { margin: 0 0 6px; font-size: 18px; color: var(--fg, #ddd); }
  h3 { margin: 18px 0 8px; font-size: 14px; color: var(--fg, #ddd); }
  .lead { margin: 0 0 12px; color: var(--fg-muted, #888); font-size: 14px; line-height: 1.5; }
  .muted { color: var(--fg-muted, #888); font-size: 13px; }
  .now { display: flex; align-items: center; gap: 8px; padding: 8px 10px; background: var(--bg-elev, #24242a); border: 1px solid var(--border, #444); border-radius: 6px; font-size: 14px; }
  .badge { font-size: 11px; padding: 1px 8px; border-radius: 9px; border: 1px solid var(--border, #444); color: var(--fg-muted, #888); }
  .badge.connected { color: var(--ok, #4cc788); border-color: var(--ok, #4cc788); }
  .badge.disconnected { color: var(--danger, #ff6b81); border-color: var(--danger, #ff6b81); }
  .hosts { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
  .hosts li { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 10px; border: 1px solid var(--border, #444); border-radius: 6px; }
  .hosts li.active { border-color: var(--accent, #5b94ff); }
  .info { display: flex; align-items: baseline; gap: 8px; min-width: 0; }
  .hn { font-weight: 600; font-size: 14px; }
  .ht { color: var(--fg-muted, #888); font-size: 12px; font-family: ui-monospace, Consolas, monospace; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tag { font-size: 11px; padding: 0 6px; border: 1px solid var(--border, #444); border-radius: 4px; color: var(--fg-muted, #888); }
  .btns { display: flex; gap: 6px; align-items: center; flex: none; }
  .cur { font-size: 12px; color: var(--accent, #5b94ff); padding: 0 6px; }
  form { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; color: var(--fg-muted, #888); }
  label.short { max-width: 140px; }
  .opt { opacity: 0.7; }
  input { padding: 6px 8px; font-size: 14px; background: var(--bg, #111); color: var(--fg, inherit); border: 1px solid var(--border, #444); border-radius: 4px; }
  input:focus { outline: none; border-color: var(--accent, #5b94ff); }
  .row { grid-column: 1 / -1; }
  button { padding: 5px 11px; border-radius: 4px; border: 1px solid var(--border, #444); background: var(--bg-elev, #24242a); color: var(--fg, inherit); font-size: 13px; cursor: pointer; }
  button:hover:not(:disabled) { background: var(--bg-hover, #333); }
  button.primary { background: var(--accent, #2f6fed); border-color: var(--accent, #2f6fed); color: #fff; }
  button:disabled { opacity: 0.5; cursor: default; }
  .log { margin: 10px 0 0; padding: 8px 10px; max-height: 140px; overflow: auto; font: 12px/1.5 ui-monospace, Consolas, monospace; background: var(--bg, #111); border: 1px solid var(--border, #444); border-radius: 4px; color: var(--fg-muted, #aaa); white-space: pre-wrap; }
  .ok { color: var(--ok, #4cc788); font-size: 13px; }
  .err { color: var(--danger, #ff6b81); font-size: 13px; }
  .help { margin-top: 18px; font-size: 13px; color: var(--fg-muted, #888); }
  .help summary { cursor: pointer; color: var(--fg, inherit); }
  .help ol { padding-left: 20px; line-height: 1.6; }
  .help pre { margin: 6px 0; padding: 6px 8px; background: var(--bg, #111); border: 1px solid var(--border, #444); border-radius: 4px; white-space: pre-wrap; word-break: break-all; font-size: 12px; }
  code { font-family: ui-monospace, Consolas, monospace; font-size: 12px; }
</style>
