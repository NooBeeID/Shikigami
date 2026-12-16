<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import type { Tab } from '../../layout/model';
  import { layout } from '../../../lib/stores/layout';
  import { PRESETS, type ViewportConfig, type ViewportPresetId, type ViewportZoom } from './presets';
  import { applyPreset, rotate, setSize, normalizeViewport, createViewportSaver, MIN_SIZE, MAX_SIZE } from './model';

  let { pane, paneId }: { pane: Tab; paneId: string } = $props();

  const tabId = untrack(() => pane.id);
  const cfg = $derived(normalizeViewport(pane.browserConfig?.viewport));

  const saver = createViewportSaver(
    (bc) => layout.updateTab(paneId, tabId, { browserConfig: bc }),
    () => pane.browserConfig,
  );

  const ZOOMS: { value: ViewportZoom; label: string }[] = [
    { value: 'fit', label: 'Fit' },
    { value: 50, label: '50%' },
    { value: 75, label: '75%' },
    { value: 100, label: '100%' },
  ];
  const TOOLTIP = 'Media query hardware (pointer, hover, resolution), meta viewport, dan safe area tidak diemulasi.';

  function commit(next: ViewportConfig) {
    saver.save(next);
    saver.flush();
  }

  function onPreset(e: Event) {
    const id = (e.currentTarget as HTMLSelectElement).value as ViewportPresetId;
    commit(applyPreset(cfg, id));
  }

  function onRotate() {
    commit(rotate(cfg));
  }

  function onZoom(z: ViewportZoom) {
    commit({ ...cfg, zoom: z });
  }

  function commitSize(el: HTMLInputElement, axis: 'w' | 'h') {
    const n = Number(el.value);
    const next = setSize(cfg, axis === 'w' ? n : cfg.width, axis === 'h' ? n : cfg.height);
    commit(next);
    el.value = String(axis === 'w' ? next.width : next.height);
  }

  function onSizeKey(e: KeyboardEvent, axis: 'w' | 'h') {
    const el = e.currentTarget as HTMLInputElement;
    if (e.key === 'Enter') {
      e.stopPropagation();
      commitSize(el, axis);
      el.blur();
    } else if (e.key === 'Escape') {
      e.stopPropagation();
      el.value = String(axis === 'w' ? cfg.width : cfg.height);
      el.blur();
    }
  }

  onDestroy(() => saver.flush());
</script>

<div class="rt" role="toolbar" aria-label="Viewport responsif">
  <select class="rt-select" value={cfg.preset} onchange={onPreset} aria-label="Preset device">
    {#each PRESETS as p (p.id)}
      <option value={p.id}>{p.label}</option>
    {/each}
  </select>
  <input
    type="number"
    class="rt-num"
    min={MIN_SIZE}
    max={MAX_SIZE}
    step="1"
    value={cfg.width}
    aria-label="Lebar viewport"
    onblur={(e) => commitSize(e.currentTarget, 'w')}
    onkeydown={(e) => onSizeKey(e, 'w')}
  />
  <span aria-hidden="true">x</span>
  <input
    type="number"
    class="rt-num"
    min={MIN_SIZE}
    max={MAX_SIZE}
    step="1"
    value={cfg.height}
    aria-label="Tinggi viewport"
    onblur={(e) => commitSize(e.currentTarget, 'h')}
    onkeydown={(e) => onSizeKey(e, 'h')}
  />
  <button
    type="button"
    class="rt-btn"
    class:active={cfg.rotated}
    onclick={onRotate}
    title="Putar (rotate)"
    aria-label="Putar viewport"
    aria-pressed={cfg.rotated}
  >
    <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.3" aria-hidden="true">
      <path d="M12 7a5 5 0 1 1-1.5-3.5" /><path d="M12 1.5v3h-3" />
    </svg>
  </button>
  <div class="rt-group" role="group" aria-label="Zoom">
    {#each ZOOMS as z (z.value)}
      <button
        type="button"
        class="rt-btn"
        class:active={cfg.zoom === z.value}
        aria-pressed={cfg.zoom === z.value}
        onclick={() => onZoom(z.value)}
      >{z.label}</button>
    {/each}
  </div>
  <span class="rt-info" tabindex="0" role="img" aria-label={TOOLTIP} title={TOOLTIP}>
    <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.2" aria-hidden="true">
      <circle cx="7" cy="7" r="5.5" /><path d="M7 6.2V10M7 4v.1" />
    </svg>
    <span class="rt-tip" role="tooltip">{TOOLTIP}</span>
  </span>
</div>

<style>
  .rt {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 0 6px;
    font-size: 12px;
    color: var(--fg, #ddd);
  }
  .rt-select,
  .rt-num,
  .rt-btn {
    height: 24px;
    box-sizing: border-box;
    border: 1px solid var(--border, #333);
    background: var(--bg, #111);
    color: inherit;
    font: inherit;
    border-radius: 4px;
  }
  .rt-select {
    padding: 0 4px;
  }
  .rt-num {
    width: 56px;
    padding: 0 4px;
  }
  .rt-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    padding: 0 8px;
    cursor: pointer;
  }
  .rt-btn:hover {
    background: var(--bg-hover, #2a2a2a);
  }
  .rt-btn.active {
    border-color: var(--accent, #4a9eff);
    color: var(--accent, #4a9eff);
  }
  .rt-group {
    display: flex;
    gap: 2px;
  }
  .rt-info {
    position: relative;
    display: inline-flex;
    align-items: center;
    color: var(--fg-muted, #999);
    cursor: help;
  }
  .rt-tip {
    display: none;
    position: absolute;
    top: 100%;
    right: 0;
    margin-top: 6px;
    z-index: 1000;
    width: 240px;
    padding: 6px 8px;
    white-space: normal;
    background: var(--bg-elev, #222);
    border: 1px solid var(--border, #333);
    border-radius: 4px;
    color: var(--fg, #ddd);
  }
  .rt-info:hover .rt-tip,
  .rt-info:focus .rt-tip {
    display: block;
  }
</style>
