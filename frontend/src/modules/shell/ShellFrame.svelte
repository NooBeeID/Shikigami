<script lang="ts">
  import { onMount } from 'svelte';
  import { get } from 'svelte/store';
  import type { Snippet } from 'svelte';
  import './shell.css';
  import { leftSidebar, rightSidebar } from '../../lib/stores/shell';
  import Resizer from './Resizer.svelte';
  import Rail from './Rail.svelte';
  import RailPanelHost from './RailPanelHost.svelte';
  import LayoutHeaderHost from './LayoutHeaderHost.svelte';
  import { installShellShortcuts } from './shortcuts';
  import NewSessionPicker from './NewSessionPicker.svelte';
  import { isMobile, mobileView, showView } from '../../lib/mobile';
  import { layout } from '../../lib/stores/layout';
  import MobileNav from '../mobile/MobileNav.svelte';
  import MobileKeys from '../mobile/MobileKeys.svelte';

  let { topbar, left, center, right }: { topbar: Snippet; left?: Snippet; center: Snippet; right: Snippet } = $props();

  onMount(() => installShellShortcuts());

  // Mode mobile: setelah mengetuk sesi atau file di panel samping, pindah ke terminal/konten.
  // Hanya perubahan layout yang menyusul ketukan (<700 ms) yang dihitung, supaya perubahan
  // di latar (sesi selesai, sinkronisasi) tidak menarik pengguna dari panel yang sedang dibaca.
  let lastTap = 0;
  onMount(() => {
    const tap = () => { lastTap = performance.now(); };
    window.addEventListener('pointerup', tap, true);
    let first = true;
    const unsub = layout.subscribe(() => {
      if (first) { first = false; return; }
      if (get(isMobile) && get(mobileView) !== 'center' && performance.now() - lastTap < 700) showView('center');
    });
    return () => { window.removeEventListener('pointerup', tap, true); unsub(); };
  });
</script>

<div
  class="shell-frame"
  class:mobile={$isMobile}
  data-view={$isMobile ? $mobileView : undefined}
  style="--left-w:{$leftSidebar.visible ? $leftSidebar.width : 0}px; --right-w:{$rightSidebar.visible ? $rightSidebar.width : 0}px"
>
  <header class="topbar-slot">{@render topbar()}</header>
  <div class="body">
    <nav class="rail-slot" aria-label="Menu utama"><Rail /></nav>
    <aside class="side left" class:hidden={!$leftSidebar.visible}>
      {#if left}{@render left()}{:else}<RailPanelHost />{/if}
      <Resizer side="left" />
    </aside>
    <main class="center">
      <LayoutHeaderHost />
      <div class="center-body">{@render center()}</div>
      {#if $isMobile}<MobileKeys />{/if}
    </main>
    <aside class="side right">
      {@render right()}
      <Resizer side="right" />
    </aside>
  </div>
  {#if $isMobile}<MobileNav />{/if}
</div>
<NewSessionPicker />

<style>
  .topbar-slot { position: relative; z-index: 30; min-width: 0; min-height: 0; overflow: visible; }
  .body {
    display: grid;
    grid-template-columns: var(--rail-w) var(--left-w) minmax(0, 1fr) var(--right-w);
    min-width: 0;
    min-height: 0;
    overflow: hidden;
  }
  .side { position: relative; overflow: hidden; min-width: 0; min-height: 0; background: var(--bg-elev); }
  .rail-slot { min-width: 0; min-height: 0; overflow: hidden; background: var(--bg-elev); border-right: 1px solid var(--border); }
  .side.left { border-right: 1px solid var(--border); }
  .side.left.hidden { border-right: 0; }
  .side.right { border-left: 1px solid var(--border); }
  .center { min-width: 0; min-height: 0; overflow: hidden; display: grid; grid-template-rows: auto minmax(0, 1fr); }
  .center-body { min-width: 0; min-height: 0; overflow: hidden; }
</style>
