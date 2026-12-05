<script lang="ts">
  import { larkSources, larkState, refreshSources, sectionOpen, type LarkState } from './store';
  import { openSettings } from '../settings';
  import TicketSection from './sections/TicketSection.svelte';
  import WikiSection from './sections/WikiSection.svelte';

  let st = $state<LarkState>({ status: 'loading' });
  let hasContent = $state(false);
  let open = $state({ tickets: true, wiki: true });

  $effect(() => larkState.subscribe((v) => { st = v; }));
  $effect(() => larkSources.subscribe((v) => { hasContent = v.tickets.length + v.wiki.length > 0; }));
  $effect(() => sectionOpen.subscribe((v) => { open = v; }));

  function reload() {
    larkState.set({ status: 'loading' });
    void refreshSources();
  }

  function toggle(k: 'tickets' | 'wiki') {
    sectionOpen.update((v) => ({ ...v, [k]: !v[k] }));
  }

  let errTitle = $derived.by(() => {
    if (st.status !== 'error') return '';
    switch (st.code) {
      case 'cli_missing': return 'lark-cli belum terpasang';
      case 'not_logged_in': return 'Belum login Lark';
      case 'permission': return `Izin Lark kurang${st.message ? `: ${st.message}` : ''}`;
      case 'timeout': return 'Waktu habis';
      default: return st.message ?? 'Terjadi galat';
    }
  });
  let needSettings = $derived(st.status === 'error' && (st.code === 'cli_missing' || st.code === 'not_logged_in'));
  let showSections = $derived(st.status === 'ready' || (st.status === 'error' && hasContent));
</script>

<section class="lark sb-panel" aria-label="Lark">
  <div class="sb-head">
    <span class="sb-title">Lark</span>
    <button class="sb-icon" type="button" title="Segarkan" aria-label="Segarkan" onclick={reload}>&#8635;</button>
  </div>
  <div class="sb-scroll">
    {#if st.status === 'loading' && !hasContent}
      <p class="sb-empty">Memuat...</p>
    {/if}
    {#if st.status === 'error'}
      <div class="sb-err" role="alert">
        <div>{errTitle}</div>
        <div class="acts">
          {#if needSettings}
            <button type="button" class="sb-btn" onclick={() => openSettings('connectors')}>Buka Pengaturan &gt; Connector</button>
          {/if}
          <button type="button" class="sb-btn" onclick={reload}>Coba lagi</button>
        </div>
      </div>
    {/if}
    {#if showSections || (st.status === 'loading' && hasContent)}
      <div class="group">
        <button type="button" class="sb-group" aria-expanded={open.tickets} onclick={() => toggle('tickets')}>
          <span class="chev" aria-hidden="true">{open.tickets ? '▾' : '▸'}</span><span class="grow">Tiket</span>
        </button>
        {#if open.tickets}<TicketSection />{/if}
      </div>
      <div class="group">
        <button type="button" class="sb-group" aria-expanded={open.wiki} onclick={() => toggle('wiki')}>
          <span class="chev" aria-hidden="true">{open.wiki ? '▾' : '▸'}</span><span class="grow">Wiki</span>
        </button>
        {#if open.wiki}<WikiSection />{/if}
      </div>
    {/if}
  </div>
</section>

<style>
  .lark { color: var(--fg); }
  .acts { display: flex; gap: 6px; flex-wrap: wrap; }
  .group:first-child .sb-group { margin-top: 2px; }
</style>
