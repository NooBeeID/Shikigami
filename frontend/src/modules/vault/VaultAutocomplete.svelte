<script lang="ts">
  import { vaultEntries, startVault } from './store';
  import { vaultQuery } from './mention';
  import { VAULT_NAME } from './names';

  // Autocomplete @Vault/nama & @Kekkai/nama untuk <textarea> biasa. Yang disisipkan hanya
  // teks rujukan (nama entry), TIDAK PERNAH nilainya. Menu dirender relatif terhadap
  // pembungkus berposisi (relative) milik pemanggil.
  let { textarea, placement = 'above' }: { textarea: HTMLTextAreaElement | undefined; placement?: 'above' | 'below' } = $props();

  startVault();

  let open = $state(false);
  let index = $state(0);
  let prefix = $state('');
  let start = $state(-1);

  const items = $derived($vaultEntries.filter((e) => e.name.startsWith(prefix)));
  const show = $derived(open && items.length > 0);

  function update() {
    const el = textarea;
    if (!el) { open = false; return; }
    const q = vaultQuery(el.value, el.selectionStart ?? el.value.length);
    if (q) {
      if (!open || q.query !== prefix) index = 0;
      open = true;
      prefix = q.query;
      start = q.start;
    } else {
      open = false;
    }
  }

  function pick(name: string) {
    const el = textarea;
    if (!el) return;
    const caret = el.selectionStart ?? el.value.length;
    const ins = name + ' ';
    el.value = el.value.slice(0, start) + ins + el.value.slice(caret);
    const pos = start + ins.length;
    el.setSelectionRange(pos, pos);
    el.dispatchEvent(new Event('input', { bubbles: true })); // sinkronkan bind:value pemanggil
    open = false;
    el.focus();
  }

  $effect(() => {
    const el = textarea;
    if (!el) return;
    const onKeydown = (e: KeyboardEvent) => {
      if (!show || e.isComposing) return;
      const n = items.length;
      if (e.key === 'ArrowDown') index = (index + 1) % n;
      else if (e.key === 'ArrowUp') index = (index - 1 + n) % n;
      else if (e.key === 'Enter' || e.key === 'Tab') pick(items[Math.min(index, n - 1)].name);
      else if (e.key === 'Escape') open = false;
      else return;
      // Dihentikan di sini agar handler Enter-kirim milik pemanggil tidak ikut jalan.
      e.preventDefault();
      e.stopPropagation();
    };
    const onKeyup = (e: KeyboardEvent) => {
      if (['ArrowDown', 'ArrowUp', 'Enter', 'Tab', 'Escape'].includes(e.key)) return;
      update();
    };
    const onBlur = () => setTimeout(() => { open = false; }, 150);
    el.addEventListener('keydown', onKeydown);
    el.addEventListener('keyup', onKeyup);
    el.addEventListener('input', update);
    el.addEventListener('click', update);
    el.addEventListener('blur', onBlur);
    return () => {
      el.removeEventListener('keydown', onKeydown);
      el.removeEventListener('keyup', onKeyup);
      el.removeEventListener('input', update);
      el.removeEventListener('click', update);
      el.removeEventListener('blur', onBlur);
    };
  });
</script>

{#if show}
  <ul class="vmenu {placement}" role="listbox" aria-label={VAULT_NAME}>
    {#each items as v, i (v.id)}
      <li role="option" aria-selected={i === index} class:active={i === index}
          onmousedown={(e) => { e.preventDefault(); pick(v.name); }}>
        <span class="nm">{v.name}</span>
        <span class="muted">{v.description || v.kind}</span>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .vmenu { position: absolute; left: 0; right: 0; z-index: 30; margin: 2px 0; padding: 2px; list-style: none;
    background: var(--bg-elev, #24242a); border: 1px solid var(--border, #35353d); border-radius: 4px;
    max-height: 180px; overflow: auto; color: var(--fg, #e6e6ea); font-size: 14px; }
  .vmenu.above { bottom: 100%; }
  .vmenu.below { top: 100%; }
  li { display: flex; gap: 8px; align-items: center; padding: 4px 8px; cursor: pointer; border-radius: 3px; }
  li.active { background: var(--bg-hover, #2f2f37); }
  .nm { font-weight: 600; }
  .muted { color: var(--fg-muted, #9b9ba6); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
