<script lang="ts">
  import { onMount, onDestroy, untrack } from 'svelte';
  import type { Snippet } from 'svelte';
  import type { Tab } from '../../layout/model';
  import { layout } from '../../../lib/stores/layout';
  import type { ViewportConfig } from './presets';
  import { setSize, normalizeViewport, effectiveScale, createViewportSaver } from './model';

  let { pane, paneId, children }: { pane: Tab; paneId: string; children: Snippet } = $props();

  const tabId = untrack(() => pane.id);

  // Padding kontainer (kiri+kanan, bawah) agar gagang yang menjorok keluar tidak terpotong.
  const PAD_X = 16;
  const PAD_Y = 8;

  let cw = $state(0);
  let ch = $state(0);
  let containerEl: HTMLDivElement | undefined = $state();
  let innerEl: HTMLDivElement | undefined = $state();
  let live = $state<ViewportConfig | null>(null);
  let frozenScale = $state<number | null>(null);
  let dragging = $state(false);

  const stored = $derived(normalizeViewport(pane.browserConfig?.viewport));
  const cfg = $derived(live ?? stored);
  const scale = $derived(frozenScale ?? effectiveScale(cfg, cw, ch));
  const outerW = $derived(cfg.width * scale);
  const outerH = $derived(cfg.height * scale);

  const saver = createViewportSaver(
    (bc) => layout.updateTab(paneId, tabId, { browserConfig: bc }),
    () => pane.browserConfig,
  );

  let ro: ResizeObserver | undefined;

  function measure() {
    if (!containerEl) return;
    cw = Math.max(0, containerEl.clientWidth - PAD_X);
    ch = Math.max(0, containerEl.clientHeight - PAD_Y);
  }

  onMount(() => {
    measure();
    ro = new ResizeObserver(measure);
    if (containerEl) ro.observe(containerEl);
  });

  type Axis = 'x' | 'y' | 'xy';
  let drag: { axis: Axis; id: number; el: HTMLElement; x0: number; y0: number; w0: number; h0: number; k: number } | null = null;

  function onHandleDown(e: PointerEvent, axis: Axis) {
    if (e.button !== 0 || !innerEl) return;
    e.preventDefault();
    const el = e.currentTarget as HTMLElement;
    el.setPointerCapture(e.pointerId);
    const rect = innerEl.getBoundingClientRect();
    const k = innerEl.offsetWidth > 0 && rect.width > 0 ? rect.width / innerEl.offsetWidth : scale || 1;
    drag = { axis, id: e.pointerId, el, x0: e.clientX, y0: e.clientY, w0: cfg.width, h0: cfg.height, k };
    frozenScale = scale;
    live = cfg;
    dragging = true;
  }

  function onHandleMove(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.id) return;
    const dw = (e.clientX - drag.x0) / drag.k;
    const dh = (e.clientY - drag.y0) / drag.k;
    const w = drag.axis === 'y' ? drag.w0 : drag.w0 + dw;
    const h = drag.axis === 'x' ? drag.h0 : drag.h0 + dh;
    const next = setSize(stored, w, h);
    live = next;
    saver.save(next);
  }

  function onHandleUp() {
    if (!drag) return;
    try {
      drag.el.releasePointerCapture(drag.id);
    } catch {
      // capture sudah lepas
    }
    drag = null;
    dragging = false;
    frozenScale = null;
    saver.flush();
    live = null;
  }

  onDestroy(() => {
    ro?.disconnect();
    saver.flush();
    drag = null;
  });
</script>

<div class="vf" class:dragging bind:this={containerEl}>
  <div class="sizer" style:width="{outerW}px" style:height="{outerH}px">
    <div
      class="inner"
      bind:this={innerEl}
      style:width="{cfg.width}px"
      style:height="{cfg.height}px"
      style:transform="scale({scale})"
    >
      {@render children()}
    </div>
    <div
      class="handle h-right"
      role="separator"
      aria-orientation="vertical"
      aria-label="Ubah lebar"
      onpointerdown={(e) => onHandleDown(e, 'x')}
      onpointermove={onHandleMove}
      onpointerup={onHandleUp}
      onpointercancel={onHandleUp}
      onlostpointercapture={onHandleUp}
    ></div>
    <div
      class="handle h-bottom"
      role="separator"
      aria-orientation="horizontal"
      aria-label="Ubah tinggi"
      onpointerdown={(e) => onHandleDown(e, 'y')}
      onpointermove={onHandleMove}
      onpointerup={onHandleUp}
      onpointercancel={onHandleUp}
      onlostpointercapture={onHandleUp}
    ></div>
    <div
      class="handle h-corner"
      role="separator"
      aria-label="Ubah lebar dan tinggi"
      onpointerdown={(e) => onHandleDown(e, 'xy')}
      onpointermove={onHandleMove}
      onpointerup={onHandleUp}
      onpointercancel={onHandleUp}
      onlostpointercapture={onHandleUp}
    ></div>
  </div>
</div>

<style>
  .vf {
    position: absolute;
    inset: 0;
    overflow: auto;
    box-sizing: border-box;
    padding: 0 8px 8px 8px;
    background: var(--bg-elev, #1a1a1a);
  }
  .sizer {
    position: relative;
    margin: 0 auto;
    flex: none;
  }
  .inner {
    position: absolute;
    top: 0;
    left: 0;
    transform-origin: top left;
  }
  .dragging :global(iframe) {
    pointer-events: none;
  }
  .handle {
    position: absolute;
    touch-action: none;
    z-index: 2;
    background: transparent;
    transition: background 0.1s;
  }
  .handle:hover {
    background: color-mix(in srgb, var(--accent, #4a9eff) 35%, transparent);
  }
  .dragging .handle {
    background: color-mix(in srgb, var(--accent, #4a9eff) 50%, transparent);
  }
  .h-right {
    top: 0;
    right: -5px;
    width: 10px;
    height: 100%;
    cursor: ew-resize;
  }
  .h-bottom {
    left: 0;
    bottom: -5px;
    height: 10px;
    width: 100%;
    cursor: ns-resize;
  }
  .h-corner {
    right: -6px;
    bottom: -6px;
    width: 14px;
    height: 14px;
    cursor: nwse-resize;
    z-index: 3;
  }
</style>
