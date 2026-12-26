<script lang="ts">
  import type { Tab } from '../layout/model';
  import { isRemote } from '../remote/host';
  import VideoPanel from './VideoPanel.svelte';
  import FramePanel from './FramePanel.svelte';
  import Divider from './Divider.svelte';
  import ChatPanel from './ChatPanel.svelte';
  import { captureFrame } from './frame';
  import { chat, discardFrame, recaptureFrame } from './session';

  let { visible }: { pane: Tab; paneId: string; visible: boolean } = $props();

  let video: HTMLVideoElement | null = $state(null);
  let leftRatio = $state(0.55);
  let videoRatio = $state(0.5);

  const capture = () => captureFrame(video);
</script>

{#if $isRemote}
  <p class="notice">Chat Layar hanya untuk Local. Pindah ke host Local agar gambar layar tidak terkirim ke server.</p>
{:else}
  <div class="screen-chat">
    <div class="left" style="flex-basis:{leftRatio * 100}%">
      <div class="top" style="flex-basis:{videoRatio * 100}%">
        <VideoPanel {visible} onVideo={(el) => (video = el)} />
      </div>
      <Divider dir="v" bind:ratio={videoRatio} />
      <div class="rest">
        <FramePanel
          frame={$chat.viewing ?? $chat.composer.frame}
          pending={!$chat.viewing}
          hasSource={!!video}
          onRecapture={() => recaptureFrame(capture)}
          onDiscard={discardFrame}
        />
      </div>
    </div>
    <Divider dir="h" bind:ratio={leftRatio} />
    <div class="rest">
      <ChatPanel {capture} hasSource={!!video} />
    </div>
  </div>
{/if}

<style>
  .notice { padding: 12px; color: var(--fg-muted, #888); }
  .screen-chat { display: flex; height: 100%; min-height: 0; min-width: 0; }
  .left { display: flex; flex-direction: column; flex-grow: 0; flex-shrink: 0; min-width: 0; min-height: 0; }
  .top { flex-grow: 0; flex-shrink: 0; min-height: 0; overflow: hidden; }
  .rest { flex: 1; min-width: 0; min-height: 0; overflow: hidden; }
</style>
