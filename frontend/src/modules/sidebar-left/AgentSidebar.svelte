<script lang="ts">
  import WorkspaceHeader from './WorkspaceHeader.svelte';
  import type { Session } from '../../lib/stores';
  import SessionGroups from './SessionGroups.svelte';
  import NewSessionMenu from './NewSessionMenu.svelte';
  import { sessionListWrapper, sidebarSections } from './registry';

  const sections = sidebarSections();
  let err = $state('');
  const onerror = (m: string) => (err = m);
</script>

{#snippet listSnippet(filter: (s: Session) => boolean)}
  <SessionGroups {onerror} {filter} />
{/snippet}

<aside class="side">
  <div class="sb-head"><span class="sb-title">Agen</span></div>
  <WorkspaceHeader {onerror} />
  <!-- Section generik opsional di panel Agen; saat ini tanpa pendaftar. -->
  {#each $sections as s (s.id)}
    {@const S = s.component}
    <S {onerror} />
  {/each}
  {#if $sessionListWrapper}
    {@const W = $sessionListWrapper}
    <W.component {onerror} list={listSnippet} />
  {:else}
    <SessionGroups {onerror} />
  {/if}
  {#if err}
    <div class="err" role="alert">
      <span class="msg">{err}</span>
      <button type="button" aria-label="Tutup pesan galat" onclick={() => (err = '')}>×</button>
    </div>
  {/if}
  <NewSessionMenu {onerror} />
</aside>

<style>
  .side { height: 100%; min-height: 0; min-width: 0; overflow: hidden; display: flex; flex-direction: column; background: var(--bg-elev, transparent); }
  .err { display: flex; align-items: flex-start; gap: 8px; margin: 0 10px 8px; padding: 8px 10px; font-size: 12.5px; color: var(--danger); background: color-mix(in srgb, var(--danger) 8%, var(--bg-elev)); border: 1px solid color-mix(in srgb, var(--danger) 35%, var(--border)); border-radius: 8px; }
  .msg { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .err button { padding: 0 4px; font-size: 15px; line-height: 1; color: inherit; background: transparent; border: 0; }
</style>
