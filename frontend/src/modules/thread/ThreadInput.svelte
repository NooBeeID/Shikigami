<script lang="ts">
  import { onMount } from 'svelte';
  import { registerThreadInputDrop } from './input-drop';
  import VaultAutocomplete from '../vault/VaultAutocomplete.svelte';

  let { threadId = '', disabled, busy = false, error = '', onsend }: {
    threadId?: string; disabled: boolean; busy?: boolean; error?: string; onsend: (text: string) => Promise<void> | void;
  } = $props();

  let text = $state('');
  let sending = $state(false);
  let area: HTMLTextAreaElement | undefined = $state();

  // Sisipkan teks (path file yang di-drop) di posisi kursor; false bila input tidak bisa menerima.
  function insertText(t: string): boolean {
    if (disabled) return false;
    const a = area;
    const start = a?.selectionStart ?? text.length;
    const end = a?.selectionEnd ?? text.length;
    text = text.slice(0, start) + t + text.slice(end);
    const pos = start + t.length;
    queueMicrotask(() => {
      a?.focus();
      a?.setSelectionRange(pos, pos);
    });
    return true;
  }

  onMount(() => (threadId ? registerThreadInputDrop(threadId, insertText) : undefined));

  const MIN_H = 88;
  const KEY = 'thread-input-height';
  let height = $state(120);
  try {
    const saved = Number(localStorage.getItem(KEY));
    if (saved >= MIN_H) height = saved;
  } catch { /* abaikan */ }

  function clamp(h: number) {
    return Math.max(MIN_H, Math.min(h, Math.round(window.innerHeight * 0.6)));
  }

  function startDrag(e: PointerEvent) {
    e.preventDefault();
    const startY = e.clientY;
    const startH = height;
    const move = (ev: PointerEvent) => { height = clamp(startH + (startY - ev.clientY)); };
    const up = () => {
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', up);
      try { localStorage.setItem(KEY, String(height)); } catch { /* abaikan */ }
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
  }

  function onGripKey(e: KeyboardEvent) {
    if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
    e.preventDefault();
    height = clamp(height + (e.key === 'ArrowUp' ? 24 : -24));
    try { localStorage.setItem(KEY, String(height)); } catch { /* abaikan */ }
  }

  async function submit() {
    const v = text.trim();
    if (!v || disabled || busy || sending) return;
    sending = true;
    try {
      await onsend(v);
      text = '';
    } catch {
      // Galat ditampilkan pemanggil lewat prop error; teks dipertahankan.
    } finally {
      sending = false;
    }
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      void submit();
    }
  }
</script>

<div class="wrap">
  <div class="grip" role="slider" aria-orientation="vertical" aria-valuemin={MIN_H} aria-valuemax={clamp(9999)} aria-valuenow={height} aria-label="Atur tinggi kolom pesan" tabindex="0" onpointerdown={startDrag} onkeydown={onGripKey}></div>
  {#if error}<div class="err" role="alert">{error}</div>{/if}
  <VaultAutocomplete textarea={area} placement="above" />
  <div class="row">
    <textarea
      bind:this={area}
      bind:value={text}
      style:height="{height}px"
      {onkeydown}
      {disabled}
      placeholder={disabled ? 'Thread sudah ditutup' : 'Tulis pesan ke master... (Enter kirim, Shift+Enter baris baru)'}
    ></textarea>
    <button type="button" onclick={submit} disabled={disabled || busy || sending || !text.trim()}>Kirim</button>
  </div>
</div>

<style>
  .wrap { position: relative; padding: 14px 16px 16px; border-top: 1px solid var(--border, #8884); }
  .grip { position: absolute; top: -3px; left: 0; right: 0; height: 7px; cursor: ns-resize; z-index: 1; }
  .grip::after { content: ''; position: absolute; left: 50%; top: 2px; width: 36px; height: 3px; margin-left: -18px; border-radius: 2px; background: var(--border, #8886); }
  .grip:hover::after, .grip:focus-visible::after { background: var(--accent, #4f8cff); }
  .grip:focus-visible { outline: none; }
  .err { color: var(--danger, #e5484d); font-size: 14px; margin-bottom: 4px; }
  .row { display: flex; gap: 10px; align-items: flex-end; }
  textarea { flex: 1; resize: none; font: inherit; font-size: 15px; line-height: 22px; color: var(--fg, #222); background: var(--bg-elev, #fff); border: 1px solid var(--border, #8884); border-radius: 6px; padding: 12px 14px; min-height: 88px; box-sizing: border-box; }
  textarea:disabled { opacity: 0.6; }
  button { font: inherit; font-size: 14px; color: var(--fg, #222); background: var(--bg-elev, #fff); border: 1px solid var(--border, #8884); border-radius: 6px; padding: 7px 12px; cursor: pointer; }
  button:hover:not(:disabled) { background: var(--bg-hover, #0001); }
  button:disabled { opacity: 0.5; cursor: default; }
</style>
