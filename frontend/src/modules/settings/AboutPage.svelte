<script lang="ts">
  import { onMount } from 'svelte';
  import { call, isWeb } from '../../lib/ipc';

  interface DaemonInfo {
    version?: string;
    pid?: number;
    startedAt?: string;
    dataDir?: string;
  }

  const appVersion = __APP_VERSION__;
  let info = $state<DaemonInfo | null>(null);
  let error = $state<string | null>(null);
  let copied = $state(false);

  const daemonVersion = $derived(info?.version ?? '');
  // App dan daemon dibuild bersama; beda versi biasanya berarti daemon lama masih hidup.
  const mismatch = $derived(!!info && daemonVersion !== '' && daemonVersion !== appVersion);

  function started(iso?: string): string {
    if (!iso) return '-';
    const d = new Date(iso);
    return isNaN(d.getTime()) ? iso : d.toLocaleString('id-ID');
  }

  async function load() {
    error = null;
    try {
      info = await call<DaemonInfo>('daemon.info');
    } catch (e) {
      info = null;
      error = e instanceof Error ? e.message : String(e);
    }
  }

  async function copy() {
    const text = [
      `Shikigami UI: ${appVersion}`,
      `Daemon: ${daemonVersion || '-'}${info?.pid ? ` (pid ${info.pid})` : ''}`,
      `Mode: ${isWeb ? 'browser' : 'aplikasi desktop'}`,
    ].join('\n');
    try {
      await navigator.clipboard.writeText(text);
      copied = true;
      setTimeout(() => (copied = false), 1500);
    } catch {
      /* clipboard tidak tersedia */
    }
  }

  onMount(load);
</script>

<section>
  <h2>Tentang</h2>

  <dl>
    <dt>Aplikasi (UI)</dt>
    <dd data-testid="app-version">{appVersion}</dd>

    <dt>Daemon</dt>
    <dd data-testid="daemon-version">{error ? 'tidak terjangkau' : daemonVersion || 'memuat...'}</dd>

    {#if info?.pid}
      <dt>PID daemon</dt>
      <dd>{info.pid}</dd>
    {/if}
    {#if info?.startedAt}
      <dt>Daemon mulai</dt>
      <dd>{started(info.startedAt)}</dd>
    {/if}
    {#if info?.dataDir}
      <dt>Folder data</dt>
      <dd class="mono">{info.dataDir}</dd>
    {/if}
    <dt>Mode</dt>
    <dd>{isWeb ? 'Browser (UI web)' : 'Aplikasi desktop'}</dd>
  </dl>

  {#if mismatch}
    <div class="warn" role="alert">
      Versi aplikasi ({appVersion}) berbeda dengan daemon ({daemonVersion}). Kemungkinan daemon lama masih berjalan.
      Tutup Shikigami, hentikan daemon lama (<code>shikigamid stop</code>), lalu buka lagi.
    </div>
  {/if}
  {#if error}<div class="error" role="alert">{error}</div>{/if}

  <div class="actions">
    <button type="button" onclick={load}>Muat ulang</button>
    <button type="button" onclick={copy}>{copied ? 'Tersalin' : 'Salin info'}</button>
  </div>
</section>

<style>
  h2 { margin: 0 0 12px; font-size: 18px; color: var(--fg, #ddd); }
  dl { display: grid; grid-template-columns: max-content 1fr; gap: 6px 16px; margin: 0 0 12px; font-size: 15px; }
  dt { color: var(--fg-muted, #888); }
  dd { margin: 0; color: var(--fg, #ddd); user-select: text; }
  .mono { font-family: ui-monospace, monospace; font-size: 14px; word-break: break-all; }
  .warn { background: #fff4d6; color: #6b4e00; border: 1px solid #e6c766; border-radius: 6px; padding: 8px 10px; font-size: 14px; margin-bottom: 12px; }
  .error { color: #e49a9a; font-size: 15px; margin-bottom: 12px; }
  code { font-family: ui-monospace, monospace; }
  .actions { display: flex; gap: 8px; }
  button { background: var(--bg-elev, #222); color: var(--fg, #ddd); border: 1px solid var(--border, #333); border-radius: 4px; padding: 4px 12px; font-size: 15px; cursor: pointer; }
  button:hover { background: var(--bg-hover, #2c2c2c); }
</style>
