<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { DEFAULT_HOSTS, getAllowlist, hostnameOnly, setAllowlist, validateHostInput } from './client';
  import { pendingHost } from './store';

  let hosts = $state<string[]>([]);
  let loading = $state(true);
  let loadError = $state<string | null>(null);
  let actionError = $state<string | null>(null);
  let input = $state('');
  let inputError = $state<string | null>(null);
  let confirmHost = $state<string | null>(null);
  let busy = $state(false);
  let inputEl = $state<HTMLInputElement | null>(null);

  const userHosts = $derived(hosts.filter((h) => !DEFAULT_HOSTS.includes(h)));

  function msg(e: unknown): string {
    return e instanceof Error ? e.message : String(e);
  }

  async function reload() {
    try {
      const r = await getAllowlist();
      hosts = r.hosts;
      loadError = null;
    } catch (e) {
      loadError = msg(e);
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    void reload();
  });

  // Prefill dari openBrowserSettings / pesan allow-host; tidak menambah otomatis.
  $effect(() => {
    const p = $pendingHost;
    if (p === null) return;
    input = p;
    inputError = null;
    confirmHost = null;
    pendingHost.set(null);
    void tick().then(() => inputEl?.focus());
  });

  function startAdd() {
    actionError = null;
    const v = validateHostInput(input);
    if (!v.ok) {
      inputError = v.error;
      return;
    }
    if (DEFAULT_HOSTS.includes(hostnameOnly(v.host))) {
      inputError = 'Host ini sudah bawaan dan selalu diizinkan.';
      return;
    }
    if (hosts.includes(v.host)) {
      inputError = 'Host ini sudah ada di daftar.';
      return;
    }
    inputError = null;
    confirmHost = v.host;
  }

  async function confirmAdd() {
    if (confirmHost === null || busy) return;
    busy = true;
    const target = confirmHost;
    try {
      await setAllowlist([...userHosts, target]);
      await reload();
      input = '';
      confirmHost = null;
    } catch (e) {
      actionError = msg(e);
      confirmHost = null;
    } finally {
      busy = false;
    }
  }

  async function remove(host: string) {
    if (busy) return;
    busy = true;
    actionError = null;
    try {
      await setAllowlist(userHosts.filter((h) => h !== host));
      await reload();
    } catch (e) {
      actionError = msg(e);
    } finally {
      busy = false;
    }
  }
</script>

<div class="page">
  <h2>Browser</h2>
  <p class="muted">
    Kelola host yang boleh dimuat di tab browser internal. Daftar ini berlaku global untuk semua workspace.
  </p>

  {#if loadError}
    <div class="error" role="alert">
      <span>{loadError}</span>
      <button type="button" onclick={() => void reload()}>Coba lagi</button>
    </div>
  {/if}
  {#if actionError}<div class="error" role="alert">{actionError}</div>{/if}

  <section>
    <h3>Host yang diizinkan</h3>
    {#if loading}
      <p class="muted">Memuat...</p>
    {:else}
      <ul>
        {#each DEFAULT_HOSTS as h (h)}
          <li>
            <span class="host">{h}</span>
            <span class="badge">bawaan</span>
          </li>
        {/each}
        {#each userHosts as h (h)}
          <li>
            <span class="host">{h}</span>
            <button type="button" aria-label={`Hapus ${h}`} disabled={busy} onclick={() => void remove(h)}
              >Hapus</button
            >
          </li>
        {/each}
      </ul>
      {#if userHosts.length === 0}<p class="muted">Belum ada host tambahan.</p>{/if}
    {/if}
  </section>

  <section>
    <form
      onsubmit={(e) => {
        e.preventDefault();
        startAdd();
      }}
    >
      <label for="browser-allow-host">Tambah host</label>
      <div class="row">
        <input
          id="browser-allow-host"
          bind:this={inputEl}
          bind:value={input}
          oninput={() => (inputError = null)}
          placeholder="mis. staging.example.test atau 192.168.1.20:8080"
          autocomplete="off"
          spellcheck="false"
        />
        <button type="submit" disabled={busy}>Tambah</button>
      </div>
      {#if inputError}<div class="error" role="alert">{inputError}</div>{/if}
    </form>

    {#if confirmHost !== null}
      <div class="confirm" role="alertdialog" aria-labelledby="browser-confirm-title">
        <strong id="browser-confirm-title">Izinkan host ini?</strong>
        <p>
          Respons dari host <code>{confirmHost}</code> akan dilepas dari header keamanannya (X-Frame-Options, CSP
          frame-ancestors) agar bisa tampil di tab browser. Tambahkan hanya host yang kamu percaya.
        </p>
        <div class="row">
          <button type="button" disabled={busy} onclick={() => void confirmAdd()}>Izinkan</button>
          <button type="button" disabled={busy} onclick={() => (confirmHost = null)}>Batal</button>
        </div>
      </div>
    {/if}
  </section>
</div>

<style>
  .page { padding: 12px 16px; display: flex; flex-direction: column; gap: 16px; overflow: auto; height: 100%; box-sizing: border-box; }
  h2 { margin: 0; font-size: 18px; color: var(--fg, #ddd); }
  h3 { margin: 0 0 8px; font-size: 16px; color: var(--fg, #ddd); }
  section { display: flex; flex-direction: column; gap: 8px; }
  label { font-size: 14px; color: var(--fg-muted, #888); }
  .muted { margin: 0; color: var(--fg-muted, #888); font-size: 15px; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  li { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 10px 12px; border: 1px solid var(--border, #333); background: var(--bg-elev, #222); border-radius: 6px; }
  .host { font-family: monospace; font-size: 15px; color: var(--fg, #ddd); }
  .badge { font-size: 13px; padding: 2px 8px; border-radius: 10px; border: 1px solid var(--border, #333); color: var(--fg-muted, #888); }
  .row { display: flex; align-items: center; gap: 8px; }
  form { display: flex; flex-direction: column; gap: 6px; }
  input { flex: 1; min-width: 0; background: var(--bg-elev, #222); color: var(--fg, #ddd); border: 1px solid var(--border, #333); border-radius: 4px; padding: 6px 8px; font-size: 15px; font-family: inherit; }
  .error { display: flex; align-items: center; gap: 12px; color: var(--danger, #e49a9a); font-size: 15px; }
  .confirm { border: 1px solid var(--border, #333); background: var(--bg-elev, #222); border-radius: 6px; padding: 10px 12px; display: flex; flex-direction: column; gap: 8px; color: var(--fg, #ddd); }
  .confirm p { margin: 0; font-size: 15px; }
  code { font-family: monospace; }
  button { background: var(--bg-elev, #222); color: var(--fg, #ddd); border: 1px solid var(--border, #333); border-radius: 4px; padding: 4px 12px; font-size: 15px; cursor: pointer; }
  button:hover:not(:disabled) { background: var(--bg-hover, #2c2c2c); }
  button:disabled { opacity: 0.6; cursor: default; }
  button:focus-visible, input:focus-visible { outline: 2px solid var(--accent, var(--fg-muted, #888)); outline-offset: 2px; }
</style>
