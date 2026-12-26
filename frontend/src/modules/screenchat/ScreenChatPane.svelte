<script lang="ts">
  import type { Tab } from '../layout/model';
  import { isRemote } from '../remote/host';
  import VideoPanel from './VideoPanel.svelte';

  let {}: { pane: Tab; paneId: string; visible: boolean } = $props();
</script>

{#if $isRemote}
  <p class="notice">Chat Layar hanya untuk Local. Pindah ke host Local agar gambar layar tidak terkirim ke server.</p>
{:else}
  <VideoPanel onVideo={() => {}} />
{/if}

<style>
  .notice { padding: 12px; color: var(--fg-muted, #888); }
</style>
