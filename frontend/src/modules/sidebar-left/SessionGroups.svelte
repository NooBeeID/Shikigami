<script lang="ts">
  import { sessions, activeWorkspace, activeWorkspaceId } from '../../lib/stores';
  import type { Session } from '../../lib/stores';
  import { layout } from '../../lib/stores/layout';
  import { allTabs } from '../layout/model';
  import { groupSessionsByProject } from './groups';
  import { sessionFilter } from './registry';
  import SessionRow from './SessionRow.svelte';

  let { onerror, filter }: { onerror: (msg: string) => void; filter?: (s: Session) => boolean } = $props();

  const visible = $derived(((s: Session) => $sessionFilter(s) && (filter ? filter(s) : true)));
  const groups = $derived(groupSessionsByProject($sessions.filter(visible), $activeWorkspace?.projects ?? [], $activeWorkspaceId));
  const shown = $derived(new Set(allTabs($layout).filter(({ tab }) => tab.kind === 'terminal' && tab.sessionId).map(({ tab }) => tab.sessionId!)));
  let collapsed = $state<Record<string, boolean>>({});
</script>

<div class="groups">
  {#if groups.length === 0}
    <div class="dim">Belum ada project</div>
  {/if}
  {#each groups as g (g.projectId)}
    <section>
      <button type="button" class="sb-group" aria-expanded={!collapsed[g.projectId]} onclick={() => (collapsed[g.projectId] = !collapsed[g.projectId])}>
        <span class="chev" aria-hidden="true">{collapsed[g.projectId] ? '▸' : '▾'}</span>
        <span class="grow">{g.name}</span>
        <span class="sb-count">{g.sessions.length}</span>
      </button>
      {#if !collapsed[g.projectId]}
        {#each g.sessions as s (s.id)}
          <SessionRow session={s} inLayout={shown.has(s.id)} {onerror} />
        {:else}
          <div class="dim empty">Belum ada sesi</div>
        {/each}
      {/if}
    </section>
  {/each}
</div>

<style>
  .groups { flex: 1; min-height: 0; overflow-y: auto; overflow-x: hidden; padding: 0 8px 10px; }
  .groups section:first-child .sb-group { margin-top: 2px; }
  .dim { font-size: 12.5px; color: var(--fg-muted); padding: 8px 12px; }
  .empty { padding-left: 24px; opacity: 0.8; }
</style>
