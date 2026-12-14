<script lang="ts">
  import { onMount, tick } from 'svelte';
  import VaultAutocomplete from '../vault/VaultAutocomplete.svelte';
  import { hint } from '../../lib/platform';

  // Kolom input opsional di bawah terminal agent: multi-baris, auto-grow, dengan autocomplete
  // @Vault/ & @Kekkai/. Enter = kirim seluruh teks (literal) ke PTY, Shift+Enter = baris baru,
  // Esc = tutup bar & kembalikan fokus ke terminal.
  let { value = $bindable(''), disabled = false, onsend, onclose }: {
    value?: string; disabled?: boolean; onsend: (text: string) => Promise<void> | void; onclose: () => void;
  } = $props();

  const MAX_LINES = 8;
  let el: HTMLTextAreaElement | undefined = $state();
  let sending = $state(false);

  function grow() {
    if (!el) return;
    el.style.height = 'auto';
    const lh = parseFloat(getComputedStyle(el).lineHeight) || 20;
    const max = lh * MAX_LINES + 14;
    el.style.height = Math.min(el.scrollHeight, max) + 'px';
  }

  $effect(() => {
    value;
    void tick().then(grow);
  });
  onMount(() => el?.focus());

  async function submit() {
    const v = value.trim();
    if (!v || disabled || sending) return;
    sending = true;
    try {
      await onsend(value);
      value = '';
    } finally {
      sending = false;
    }
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      void submit();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      onclose();
    }
  }
</script>

<div class="bar">
  <VaultAutocomplete textarea={el} placement="above" />
  <textarea
    bind:this={el}
    bind:value
    {onkeydown}
    {disabled}
    rows="1"
    aria-label="Prompt bar"
    placeholder={`Tulis prompt ke agent… Enter kirim · Shift+Enter baris baru · @Kekkai/nama · Esc kembali (${hint('⌘L', 'Ctrl+Shift+L')} tutup)`}
  ></textarea>
  <button type="button" onclick={submit} disabled={disabled || sending || !value.trim()}>Kirim</button>
</div>

<style>
  .bar { position: relative; display: flex; gap: 8px; align-items: flex-end; padding: 8px 10px; background: var(--bg-elev, #24242a); border-top: 1px solid var(--border, #35353d); }
  textarea { flex: 1; resize: none; font: inherit; font-size: 14px; line-height: 20px; color: var(--fg, #e6e6ea); background: var(--bg, #1b1b1f); border: 1px solid var(--border, #35353d); border-radius: 6px; padding: 6px 10px; box-sizing: border-box; max-height: 200px; overflow-y: auto; }
  textarea:focus { outline: 2px solid var(--accent, #5b94ff); outline-offset: -1px; }
  button { font: inherit; font-size: 13px; color: var(--fg, #e6e6ea); background: var(--bg, #1b1b1f); border: 1px solid var(--border, #35353d); border-radius: 6px; padding: 6px 12px; cursor: pointer; }
  button:hover:not(:disabled) { background: var(--bg-hover, #2f2f37); }
  button:disabled { opacity: 0.5; cursor: default; }
</style>
