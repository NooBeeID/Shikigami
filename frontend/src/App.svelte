<script lang="ts">
  import './styles/theme.css';
  import './styles/base.css';
  import './styles/sidebar.css';
  import { onMount, onDestroy } from 'svelte';
  import { get } from 'svelte/store';
  import { connection, initStores, activeWorkspaceId, openWorkspace, workspaces } from './lib/stores';
  import LayoutArea from './modules/layout/LayoutArea.svelte';
  import { Welcome } from './modules/welcome';
  import { ShellFrame, RightPanel } from './modules/shell';
  import './modules/shell/register';
  import Topbar from './modules/topbar/Topbar.svelte';
  import RailPanelHost from './modules/shell/RailPanelHost.svelte';
  import Palette from './modules/palette/Palette.svelte';
  import Toast from './modules/openfolder/Toast.svelte';
  import { SettingsModal } from './modules/settings';
  import ZoomHud from './modules/zoom/ZoomHud.svelte';
  import ApprovalPrompt from './modules/vault/ApprovalPrompt.svelte';
  import RemoteFolderPicker from './modules/remote/RemoteFolderPicker.svelte';
  import ConnectionBanner from './modules/remote/ConnectionBanner.svelte';
  import { hostState, connectHost, setReopenProvider, takeReopenWorkspace } from './modules/remote/host';
  import { isWeb } from './lib/ipc';
  import { webState, setWebReopenProvider } from './lib/web';
  import { WebLogin, WebBanner } from './modules/web';

  let dispose: (() => void) | null = null;

  async function start() {
    dispose?.();
    dispose = null;
    dispose = await initStores();
    // Setelah tersambung ulang ke server: kembali ke workspace yang sedang dibuka.
    const reopen = takeReopenWorkspace();
    if (reopen && get(workspaces).some((w) => w.id === reopen)) {
      try { await openWorkspace(reopen); } catch { /* biarkan di layar awal */ }
    }
  }
  setReopenProvider(() => get(activeWorkspaceId));
  setWebReopenProvider(() => get(activeWorkspaceId));

  onMount(() => {
    void start();
  });
  onDestroy(() => dispose?.());
</script>

{#if isWeb && $webState === 'login'}
  <WebLogin />
{:else if $connection.state === 'error'}
  <div class="center">
    <h2>Tidak bisa terhubung ke daemon</h2>
    <p class="msg">{$connection.message}</p>
    <button onclick={start}>Coba lagi</button>
    {#if $hostState.active !== ''}
      <p class="msg">Sedang bekerja di server <b>{$hostState.active}</b>.</p>
      <button onclick={() => connectHost('')}>Pindah ke Local</button>
    {/if}
  </div>
{:else if $connection.state === 'connecting'}
  <div class="center"><p>Menghubungkan ke daemon...</p></div>
{:else}
  <ShellFrame>
    {#snippet topbar()}<Topbar />{/snippet}
    {#snippet left()}<RailPanelHost />{/snippet}
    {#snippet center()}{#if $activeWorkspaceId === null}<Welcome />{:else}<LayoutArea />{/if}{/snippet}
    {#snippet right()}<RightPanel />{/snippet}
  </ShellFrame>
  <Palette />
  <SettingsModal />
  <div class="toast-host"><Toast /></div>
  <ZoomHud />
  <ApprovalPrompt />
  <RemoteFolderPicker />
  <ConnectionBanner />
  {#if isWeb}<WebBanner />{/if}
{/if}

<style>
  .center {
    height: 100%;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    text-align: center;
  }
  .msg { color: var(--fg-muted); max-width: 60ch; margin: 0; }
  h2 { margin: 0; }
  .toast-host { position: fixed; right: 12px; bottom: 12px; z-index: 50; pointer-events: none; }
</style>
