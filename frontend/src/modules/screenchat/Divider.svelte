<script lang="ts">
  // Pembatas geser. ratio = porsi sisi pertama terhadap elemen induk.
  let { dir, ratio = $bindable() }: { dir: 'h' | 'v'; ratio: number } = $props();

  const clamp = (n: number) => Math.min(0.8, Math.max(0.2, n));

  function onDown(e: PointerEvent) {
    const el = e.currentTarget as HTMLElement;
    el.setPointerCapture(e.pointerId);
    e.preventDefault();
  }

  function onMove(e: PointerEvent) {
    const el = e.currentTarget as HTMLElement;
    if (!el.hasPointerCapture(e.pointerId) || !el.parentElement) return;
    const r = el.parentElement.getBoundingClientRect();
    ratio = clamp(dir === 'h' ? (e.clientX - r.left) / r.width : (e.clientY - r.top) / r.height);
  }

  function onKey(e: KeyboardEvent) {
    const step = e.key === (dir === 'h' ? 'ArrowLeft' : 'ArrowUp') ? -0.05 : e.key === (dir === 'h' ? 'ArrowRight' : 'ArrowDown') ? 0.05 : 0;
    if (!step) return;
    e.preventDefault();
    ratio = clamp(ratio + step);
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
  class="divider {dir}"
  role="separator"
  tabindex="0"
  aria-orientation={dir === 'h' ? 'vertical' : 'horizontal'}
  aria-valuenow={Math.round(ratio * 100)}
  onpointerdown={onDown}
  onpointermove={onMove}
  onkeydown={onKey}
></div>

<style>
  .divider { flex: 0 0 5px; background: var(--border, #444); touch-action: none; }
  .divider.h { cursor: col-resize; }
  .divider.v { cursor: row-resize; }
  .divider:hover, .divider:focus-visible { background: var(--accent, #4a8fe7); outline: none; }
</style>
