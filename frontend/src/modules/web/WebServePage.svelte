<script lang="ts">
  import { onMount } from 'svelte';
  import { call } from '../../lib/ipc';

  interface Config { enabled: boolean; port: number; noAuth: boolean; allowHosts: string[]; tailscaleServe: boolean }
  interface TS { installed: boolean; running: boolean; dnsName: string; serving: boolean; error?: string }
  interface Status { config: Config; running: boolean; forced: boolean; addr: string; url?: string; error?: string; hasToken: boolean; tailscale: TS }

  let st = $state<Status | null>(null);
  let port = $state(8787);
  let noAuth = $state(false);
  let tsServe = $state(false);
  let hosts = $state<string[]>([]);
  let newHost = $state('');
  let busy = $state(false);
  let err = $state('');
  let token = $state('');
  let showToken = $state(false);
  let copied = $state('');

  const dirty = $derived(
    !!st && (port !== st.config.port || noAuth !== st.config.noAuth || tsServe !== st.config.tailscaleServe ||
      hosts.join(',') !== st.config.allowHosts.join(',')),
  );

  function adopt(s: Status) {
    st = s;
    port = s.config.port;
    noAuth = s.config.noAuth;
    tsServe = s.config.tailscaleServe;
    hosts = [...s.config.allowHosts];
  }

  async function refresh(keepForm = false) {
    try {
      const s = await call<Status>('web.status');
      if (keepForm) st = s;
      else adopt(s);
    } catch (e) {
      err = String(e);
    }
  }

  onMount(() => {
    void refresh();
    const t = setInterval(() => void refresh(true), 4000);
    return () => clearInterval(t);
  });

  async function run<T>(fn: () => Promise<T>) {
    busy = true;
    err = '';
    try {
      return await fn();
    } catch (e) {
      err = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  const cfg = (): Config => ({ enabled: st?.config.enabled ?? false, port: Number(port), noAuth, allowHosts: hosts, tailscaleServe: tsServe });

  async function save() {
    const s = await run(() => call<Status>('web.configure', cfg()));
    if (s) adopt(s);
    else await refresh(true);
  }
  async function toggle() {
    if (!st) return;
    if (dirty) {
      const s = await run(() => call<Status>('web.configure', cfg()));
      if (!s) return;
      adopt(s);
    }
    const s = await run(() => call<Status>(st!.running ? 'web.stop' : 'web.start'));
    if (s) adopt(s);
    else await refresh(true);
  }

  function addHost(h = newHost) {
    h = h.trim().toLowerCase();
    if (h && !hosts.includes(h)) hosts = [...hosts, h];
    newHost = '';
  }
  function removeHost(h: string) {
    hosts = hosts.filter((x) => x !== h);
  }

  async function revealToken() {
    if (showToken) { showToken = false; return; }
    const r = await run(() => call<{ token: string }>('web.token'));
    if (r) { token = r.token; showToken = true; }
  }
  async function rotate() {
    if (!confirm('Ganti token? Semua browser yang sedang login akan keluar.')) return;
    const r = await run(() => call<{ token: string }>('web.rotate'));
    if (r) { token = r.token; showToken = true; await refresh(true); }
  }
  async function copy(what: string, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = what;
      setTimeout(() => (copied = ''), 1500);
    } catch {
      /* clipboard tidak tersedia */
    }
  }
</script>

<section>
  <h2>Server web</h2>
  <p class="muted">Sajikan Shikigami ke browser (laptop, iPad, HP) lewat jaringan Tailscale Anda. Server hanya mendengarkan di <code>127.0.0.1</code>; akses dari luar lewat <code>tailscale serve</code>.</p>

  {#if !st}
    <p class="muted">Memuat…</p>
  {:else}
    <div class="status">
      <span class="dot" class:on={st.running}></span>
      <strong>{st.running ? 'Berjalan' : 'Mati'}</strong>
      {#if st.running}<span class="muted">di {st.addr}</span>{/if}
      <button type="button" class="primary" disabled={busy || st.forced} onclick={toggle}>
        {st.running ? 'Hentikan' : dirty ? 'Simpan & jalankan' : 'Jalankan'}
      </button>
    </div>

    {#if st.forced}
      <p class="warn">Daemon dijalankan dengan flag <code>--web</code>. Pengaturan di sini tidak bisa diubah sampai daemon dijalankan ulang tanpa flag itu.</p>
    {/if}
    {#if st.error}<p class="err" role="alert">{st.error}</p>{/if}
    {#if err}<p class="err" role="alert">{err}</p>{/if}

    {#if st.running && st.url}
      <div class="row">
        <span class="lbl">Alamat</span>
        <code class="url">{st.url}</code>
        <button type="button" onclick={() => copy('url', st!.url!)}>{copied === 'url' ? 'Tersalin' : 'Salin'}</button>
      </div>
    {/if}

    <fieldset disabled={st.forced}>
      <div class="row">
        <label class="lbl" for="web-port">Port</label>
        <input id="web-port" type="number" min="1" max="65535" bind:value={port} />
      </div>

      <div class="row">
        <label class="chk"><input type="checkbox" bind:checked={tsServe} disabled={!st.tailscale.installed} /> Publikasikan lewat Tailscale (<code>tailscale serve</code>)</label>
      </div>
      <p class="hint">
        {#if !st.tailscale.installed}
          Tailscale tidak ditemukan di mesin ini.
        {:else if !st.tailscale.running}
          Tailscale terpasang tetapi belum aktif. Nyalakan dulu.
        {:else}
          Perangkat ini: <code>{st.tailscale.dnsName}</code>{st.tailscale.serving ? ' (sedang dipublikasikan)' : ''}
        {/if}
      </p>

      <div class="row">
        <label class="chk"><input type="checkbox" bind:checked={noAuth} /> Tanpa token</label>
      </div>
      {#if noAuth}
        <p class="warn">Siapa pun yang bisa menjangkau alamat ini langsung punya akses shell di mesin ini. Pastikan tailnet Anda hanya berisi perangkat sendiri (atau batasi lewat ACL) dan jangan pakai Tailscale Funnel.</p>
      {/if}

      <div class="hosts">
        <span class="lbl">Host yang diizinkan</span>
        <p class="hint">
          {#if noAuth}
            Kosong = semua <code>*.ts.net</code>. Isi untuk membatasi hanya ke nama ini (lebih aman).
          {:else}
            Hanya berlaku pada mode tanpa token.
          {/if}
        </p>
        <div class="chips">
          {#each hosts as h (h)}
            <span class="chip">{h}<button type="button" aria-label={'Hapus ' + h} onclick={() => removeHost(h)}>×</button></span>
          {/each}
        </div>
        <div class="row">
          <input type="text" placeholder="nama.tailnet.ts.net" bind:value={newHost} spellcheck="false" onkeydown={(e) => e.key === 'Enter' && addHost()} aria-label="Tambah host" />
          <button type="button" disabled={!newHost.trim()} onclick={() => addHost()}>Tambah</button>
        </div>
        {#if st.tailscale.dnsName && !hosts.includes(st.tailscale.dnsName)}
          <button type="button" class="link" onclick={() => addHost(st!.tailscale.dnsName)}>+ Pakai {st.tailscale.dnsName}</button>
        {/if}
      </div>
    </fieldset>

    {#if !st.forced}
      <div class="row">
        <button type="button" class="primary" disabled={busy || !dirty} onclick={save}>
          {st.running ? 'Simpan & mulai ulang' : 'Simpan'}
        </button>
        {#if dirty}<span class="muted">Ada perubahan yang belum disimpan</span>{/if}
      </div>
    {/if}

    {#if !noAuth}
      <div class="tok">
        <span class="lbl">Token login</span>
        <div class="row">
          {#if showToken}<code class="url">{token}</code>{:else}<span class="muted">Disembunyikan</span>{/if}
          <button type="button" onclick={revealToken}>{showToken ? 'Sembunyikan' : 'Tampilkan'}</button>
          {#if showToken}<button type="button" onclick={() => copy('tok', token)}>{copied === 'tok' ? 'Tersalin' : 'Salin'}</button>{/if}
          <button type="button" onclick={rotate}>Ganti token</button>
        </div>
      </div>
    {/if}
  {/if}
</section>

<style>
  h2 { margin: 0 0 8px; font-size: 18px; }
  .muted { color: var(--fg-muted, #888); line-height: 1.5; }
  .hint { margin: 2px 0 10px 24px; color: var(--fg-muted, #888); font-size: 13px; }
  .warn { margin: 6px 0 10px; padding: 8px 10px; border-radius: 6px; font-size: 13px; line-height: 1.5; background: rgba(210, 153, 34, 0.15); border: 1px solid rgba(210, 153, 34, 0.5); }
  .err { color: var(--danger, #f85149); font-size: 13px; }
  .status { display: flex; align-items: center; gap: 8px; margin: 12px 0; }
  .status .primary { margin-left: auto; }
  .dot { width: 10px; height: 10px; border-radius: 50%; background: var(--fg-muted, #888); }
  .dot.on { background: #3fb950; }
  .row { display: flex; align-items: center; gap: 8px; margin: 8px 0; flex-wrap: wrap; }
  .lbl { min-width: 70px; font-size: 13px; color: var(--fg-muted, #888); }
  .chk { display: flex; align-items: center; gap: 8px; }
  fieldset { border: 0; padding: 0; margin: 12px 0; min-width: 0; }
  input[type='number'] { width: 90px; }
  input[type='text'] { flex: 1; min-width: 180px; }
  input[type='text'], input[type='number'] { padding: 5px 8px; border-radius: 6px; border: 1px solid var(--border, #444); background: var(--bg, #111); color: var(--fg, inherit); }
  button { padding: 5px 12px; border-radius: 6px; border: 1px solid var(--border, #444); background: var(--bg-hover, #333); color: var(--fg, inherit); cursor: pointer; }
  button:disabled { opacity: 0.5; cursor: default; }
  button.primary { background: var(--accent, #4c8dff); border-color: var(--accent, #4c8dff); color: #fff; }
  button.link { border: 0; background: transparent; color: var(--accent, #4c8dff); padding: 2px 0; }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; margin: 6px 0; }
  .chip { display: inline-flex; align-items: center; gap: 4px; padding: 2px 4px 2px 10px; border-radius: 12px; background: var(--bg-hover, #333); font-size: 13px; font-family: var(--mono, monospace); }
  .chip button { border: 0; background: transparent; padding: 0 6px; font-size: 16px; line-height: 1; }
  .url { overflow-wrap: anywhere; }
  .tok { margin-top: 18px; padding-top: 12px; border-top: 1px solid var(--border, #444); }
  code { font-family: var(--mono, monospace); background: rgba(127, 127, 127, 0.18); padding: 1px 4px; border-radius: 3px; }
</style>
