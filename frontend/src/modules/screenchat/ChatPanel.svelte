<script lang="ts">
  import { tick } from 'svelte';
  import MarkdownView from '../files/viewer/MarkdownView.svelte';
  import { call } from '../../lib/ipc';
  import { frameURL } from './frame';
  import { cancel, chat, mark, newConversation, replyToMessage, send, setText, stopReply, summarize, viewFrame } from './session';

  let { capture, hasSource }: { capture: () => string | null; hasSource: boolean } = $props();

  let list: HTMLDivElement | undefined = $state();
  let folderError = $state('');
  let input: HTMLTextAreaElement | undefined = $state();

  function reply(i: number) {
    replyToMessage(i);
    input?.focus();
  }

  // Ikuti jawaban yang sedang mengalir selama pengguna memang ada di bawah.
  let stick = true;
  const onScroll = () => {
    if (list) stick = list.scrollHeight - list.scrollTop - list.clientHeight < 40;
  };
  $effect(() => {
    void $chat.messages;
    if (stick) void tick().then(() => list?.scrollTo({ top: list.scrollHeight }));
  });

  function submit() {
    stick = true;
    send();
  }

  function onKey(e: KeyboardEvent) {
    if (e.key !== 'Enter' || e.shiftKey || e.isComposing) return;
    e.preventDefault();
    submit();
  }

  async function openFolder() {
    folderError = '';
    try {
      await call('screenchat.openFolder', { conversationId: $chat.conversationId });
    } catch (e) {
      folderError = e instanceof Error ? e.message : String(e);
    }
  }
</script>

<div class="chat-panel">
  {#if $chat.messages.length}
    <div class="tools">
      <button type="button" disabled={!$chat.conversationId || !!$chat.pendingId || $chat.marking} onclick={summarize}>Rangkum</button>
      <button type="button" disabled={!$chat.conversationId} onclick={openFolder}>Buka folder</button>
      <button type="button" disabled={!!$chat.pendingId || $chat.marking} onclick={newConversation}>Percakapan baru</button>
    </div>
  {/if}
  <div class="list" bind:this={list} onscroll={onScroll}>
    {#if !$chat.messages.length}
      <p class="empty">Tanyakan apa saja tentang yang tampil di layar.</p>
    {/if}
    {#each $chat.messages as m, i}
      <div class="msg {m.role}">
        {#if m.frame}
          <button type="button" class="thumb" title="Lihat frame ini" onclick={() => viewFrame(m.frame!)}>
            <img src={frameURL(m.frame)} alt="Frame pertanyaan ini" />
          </button>
        {/if}
        {#if m.role === 'moment'}<div class="label">Momen ditandai</div>{/if}
        {#if m.summary}<div class="label">Rangkuman training</div>{/if}
        {#if m.reply}<div class="quote">{m.reply.text}</div>{/if}
        {#if m.role !== 'ai'}
          <div class="text">{m.text}</div>
        {:else if m.text}
          <MarkdownView source={m.text} compact />
        {:else if !m.error && m.id === $chat.pendingId}
          <div class="wait">Menjawab…</div>
        {/if}
        {#if m.error}<div class="error">{m.error}</div>{/if}
        {#if (m.text || m.role === 'moment') && !($chat.pendingId && m.id === $chat.pendingId)}
          <button type="button" class="reply" onclick={() => reply(i)}>Balas</button>
        {/if}
      </div>
    {/each}
  </div>
  {#if folderError}<div class="error pad">{folderError}</div>{/if}
  {#if $chat.composer.reply}
    <div class="replying">
      <div class="quote">Membalas: {$chat.composer.reply.text}</div>
      <button type="button" title="Batal balas" aria-label="Batal balas" onclick={() => stopReply(capture)}>✕</button>
    </div>
  {/if}
  <div class="composer">
    <textarea
      bind:this={input}
      rows="2"
      placeholder="Tanya… (Enter kirim, Shift+Enter baris baru)"
      value={$chat.composer.text}
      oninput={(e) => setText(e.currentTarget.value, capture)}
      onkeydown={onKey}
    ></textarea>
    <div class="actions">
      {#if $chat.pendingId}
        <button type="button" onclick={cancel}>Batal</button>
      {:else}
        <button type="button" disabled={!$chat.composer.text.trim()} onclick={submit}>Kirim</button>
      {/if}
      <button
        type="button"
        title="Simpan frame dan teks di kotak ketik tanpa bertanya"
        disabled={$chat.marking || (!hasSource && !$chat.composer.text.trim())}
        onclick={() => mark(capture)}>Tandai</button>
    </div>
  </div>
</div>

<style>
  .chat-panel { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .list { flex: 1; min-height: 0; overflow: auto; padding: 8px; display: flex; flex-direction: column; gap: 10px; }
  .empty, .wait { color: var(--fg-muted, #888); }
  .msg { user-select: text; overflow-wrap: anywhere; }
  .msg.user { align-self: flex-end; max-width: 85%; background: var(--bg-hover, #333); border-radius: 8px; padding: 6px 10px; }
  .msg.ai { align-self: stretch; }
  .text { white-space: pre-wrap; }
  .thumb { background: none; border: 0; padding: 0; margin-bottom: 4px; cursor: pointer; }
  .thumb img { max-width: 160px; max-height: 90px; border-radius: 4px; display: block; }
  .error { color: var(--danger, #e5534b); }
  .pad { padding: 0 8px; }
  .tools { display: flex; flex-wrap: wrap; gap: 8px; padding: 6px 8px; border-bottom: 1px solid var(--border, #444); }
  .label { font-size: 12px; color: var(--fg-muted, #888); }
  .msg.moment { align-self: flex-end; max-width: 85%; border: 1px solid var(--border, #444); border-radius: 8px; padding: 6px 10px; }
  .quote { min-width: 0; font-size: 12px; color: var(--fg-muted, #888); border-left: 2px solid var(--accent, #4a8fe7); padding-left: 6px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .reply { background: none; border: 0; padding: 2px 0; font-size: 12px; color: var(--fg-muted, #888); cursor: pointer; }
  .reply:hover, .reply:focus-visible { color: var(--accent, #4a8fe7); }
  .replying { display: flex; align-items: center; gap: 8px; padding: 6px 8px 0; border-top: 1px solid var(--border, #444); }
  .replying .quote { flex: 1; }
  .composer { display: flex; gap: 8px; padding: 8px; border-top: 1px solid var(--border, #444); }
  textarea { flex: 1; min-width: 0; resize: none; font: inherit; color: inherit; background: var(--bg-elev, #222); border: 1px solid var(--border, #444); border-radius: 6px; padding: 6px 8px; }
  .actions { display: flex; flex-direction: column; gap: 4px; }
</style>
