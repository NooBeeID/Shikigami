<script lang="ts">
  import { grimoire, startGrimoireStore, stopGrimoireStore, generate, type GrimoireState } from './store';
  import { activeProject, activeWorkspaceId } from '../../lib/stores';
  import { openGrimoirePage } from './openPage';
  import type { GrimoireChapter } from './client';
  import LawsSlot from './laws/LawsSlot.svelte';
  import { lawsViewOpen } from './laws/lawsStore';
  import StaleSlot from './stale/StaleSlot.svelte';
  import StaleBadge from './stale/StaleBadge.svelte';
  import LlmSettings from './llm/LlmSettings.svelte';

  let s = $state<GrimoireState>({ projectId: null, exists: false, building: false, books: [], error: null });
  let expanded = $state<Record<string, boolean>>({});
  let openError = $state<string | null>(null);
  let lastProject: string | null = null;

  $effect(() => grimoire.subscribe((v) => { s = v; }));
  $effect(() => {
    startGrimoireStore();
    return () => stopGrimoireStore();
  });

  // Reset status lipat dan galat lokal saat project berganti
  $effect(() => {
    const id = s.projectId;
    if (id !== lastProject) {
      lastProject = id;
      expanded = {};
      openError = null;
    }
  });

  function toggleBook(name: string) {
    expanded = { ...expanded, [name]: !expanded[name] };
  }

  function openChapter(c: GrimoireChapter) {
    if (!s.projectId) return;
    openError = null;
    void openGrimoirePage(s.projectId, c.path).catch((e) => {
      openError = e instanceof Error ? e.message : String(e);
    });
  }

  function rebuild() {
    void generate();
  }

  let errText = $derived(s.error ?? openError);
</script>

<section class="grimoire sb-panel" aria-label="Grimoire">
  <div class="sb-head">
    <span class="sb-title">Grimoire</span>
    {#if s.exists && !s.building && s.projectId}
      <button class="sb-icon" type="button" title="Bangun ulang grimoire" aria-label="Bangun ulang grimoire" onclick={rebuild}>&#8635;</button>
    {/if}
  </div>
  <LawsSlot projectId={s.projectId} exists={s.exists} />
  <StaleSlot projectId={s.projectId} exists={s.exists} />
  {#if $lawsViewOpen && s.projectId && s.exists}
    <!-- editor laws menggantikan daftar buku -->
  {:else if !$activeWorkspaceId}
    <div class="sb-empty">Tidak ada workspace aktif</div>
  {:else if !$activeProject || !s.projectId}
    <div class="sb-empty">Pilih project</div>
  {:else}
    {#if s.building}
      <div class="sb-empty" role="status">Membangun...</div>
    {/if}
    {#if !s.exists}
      {#if s.building}
        <button class="generate sb-btn primary" type="button" disabled>Generate Grimoire</button>
      {:else}
        <button class="generate sb-btn primary" type="button" onclick={generate}>Generate Grimoire</button>
      {/if}
    {:else if s.books.length === 0}
      <div class="sb-empty">Grimoire kosong</div>
    {:else}
      <div class="list">
        {#each s.books as b (b.name)}
          <button class="book" type="button" aria-expanded={!!expanded[b.name]} onclick={() => toggleBook(b.name)}>
            <span class="arrow" aria-hidden="true">{expanded[b.name] ? '▾' : '▸'}</span>
            <span class="name">{b.name}</span>
            {#if b.chapters.some((c) => c.stale)}<StaleBadge />{/if}
            <span class="sb-count">{b.chapters.length}</span>
          </button>
          {#if expanded[b.name]}
            <ul class="chapters">
              {#each b.chapters as c (c.path)}
                <li>
                  <button class="chapter" type="button" onclick={() => openChapter(c)} title={c.path}>
                    <span class="name">{c.name}</span>
                    {#if c.stale}<StaleBadge />{/if}
                  </button>
                </li>
              {/each}
            </ul>
          {/if}
        {/each}
      </div>
    {/if}
  {/if}
  {#if errText}
    <div class="sb-empty err" role="alert" title={errText}>{errText}</div>
  {/if}
  <LlmSettings projectId={s.projectId} exists={s.exists} />
</section>

<style>
  .grimoire { color: var(--fg); min-height: 0; }
  .book, .chapter {
    background: none; border: none; color: inherit; font: inherit; font-size: 13px; text-align: left; cursor: pointer; width: 100%;
    min-height: 28px; display: flex; align-items: center; gap: 6px; overflow: hidden; border-radius: var(--sb-radius); padding-right: 8px;
  }
  .book:hover, .chapter:hover, .book:focus-visible, .chapter:focus-visible { background: var(--bg-hover); }
  .book:focus-visible, .chapter:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .book { padding-left: 8px; font-weight: 500; }
  .chapter { padding-left: 28px; color: var(--fg-muted); }
  .chapter:hover { color: var(--fg); }
  .arrow { flex: none; width: 10px; font-size: 10px; text-align: center; color: var(--fg-muted); }
  .name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .generate { margin: 6px 12px; width: auto; justify-content: center; }
  .err { color: var(--danger); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .chapters { list-style: none; margin: 0; padding: 0; }
  .list { flex: 1; overflow-y: auto; overflow-x: hidden; min-height: 0; padding: 0 8px 10px; }
</style>
