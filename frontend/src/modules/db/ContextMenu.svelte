<script lang="ts" module>
  export interface MenuItem {
    label: string;
    run?: () => void | Promise<void>;
    disabled?: boolean;
    title?: string;
    sep?: boolean;
  }
</script>

<script lang="ts">
  import { onMount } from 'svelte';

  let { x, y, items, onClose }: { x: number; y: number; items: MenuItem[]; onClose: () => void } = $props();

  let root: HTMLDivElement | undefined = $state();
  let pos = $state({ left: 0, top: 0 });
  $effect.pre(() => {
    pos = { left: x, top: y };
  });

  function buttons(): HTMLButtonElement[] {
    return root ? Array.from(root.querySelectorAll<HTMLButtonElement>('button[role="menuitem"]:not(:disabled)')) : [];
  }

  function pick(it: MenuItem) {
    onClose();
    void it.run?.();
  }

  onMount(() => {
    if (root) {
      pos = {
        left: Math.max(4, Math.min(x, window.innerWidth - root.offsetWidth - 4)),
        top: Math.max(4, Math.min(y, window.innerHeight - root.offsetHeight - 4)),
      };
    }
    buttons()[0]?.focus();
    const onDown = (e: PointerEvent) => {
      if (!root?.contains(e.target as Node)) onClose();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onClose();
      } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        const list = buttons();
        if (!list.length) return;
        e.preventDefault();
        const i = list.indexOf(document.activeElement as HTMLButtonElement);
        const next = i < 0 ? (e.key === 'ArrowDown' ? 0 : list.length - 1) : (i + (e.key === 'ArrowDown' ? 1 : -1) + list.length) % list.length;
        list[next].focus();
      }
    };
    const close = () => onClose();
    window.addEventListener('pointerdown', onDown, true);
    window.addEventListener('keydown', onKey, true);
    window.addEventListener('scroll', close, true);
    window.addEventListener('blur', close);
    return () => {
      window.removeEventListener('pointerdown', onDown, true);
      window.removeEventListener('keydown', onKey, true);
      window.removeEventListener('scroll', close, true);
      window.removeEventListener('blur', close);
    };
  });
</script>

<div class="cm" role="menu" tabindex="-1" aria-label="Menu" bind:this={root} style="left:{pos.left}px;top:{pos.top}px" oncontextmenu={(e) => e.preventDefault()}>
  {#each items as it, i (i)}
    {#if it.sep}
      <div class="sep" role="separator"></div>
    {:else}
      <button type="button" role="menuitem" disabled={it.disabled} title={it.title} onclick={() => pick(it)}>{it.label}</button>
    {/if}
  {/each}
</div>

<style>
  .cm { position: fixed; z-index: 9000; min-width: 210px; padding: 4px; background: var(--bg-elev, #222); border: 1px solid var(--border, #444); border-radius: 6px; box-shadow: 0 4px 14px rgba(0, 0, 0, 0.35); color: var(--fg, #ddd); font-size: 13px; display: flex; flex-direction: column; }
  button { background: none; border: 0; color: inherit; font: inherit; text-align: left; padding: 5px 10px; border-radius: 4px; cursor: pointer; }
  button:hover:not(:disabled), button:focus-visible { background: var(--bg-hover, #333); outline: none; }
  button:disabled { opacity: 0.45; cursor: default; }
  .sep { height: 1px; margin: 4px 0; background: var(--border, #444); }
</style>
