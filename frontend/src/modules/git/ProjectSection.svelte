<script lang="ts">
  import type { Provider, Repo } from './client';
  import { collapsed, isSectionOpen, repoKey, toggleSection } from './store';
  import MrList from './MrList.svelte';
  import PipelineList from './PipelineList.svelte';

  let { provider, repo, index = 0 }: { provider: Provider; repo: Repo; index?: number } = $props();

  let map = $state<Record<string, boolean>>({});
  $effect(() => collapsed.subscribe((v) => { map = v; }));

  let key = $derived(repoKey(repo));
  let open = $derived(isSectionOpen(map, key, index));
  let name = $derived(repo.projects.map((p) => p.name).join(', ') || repo.projectName);
</script>

<div class="group">
  <button type="button" class="sb-group head" aria-expanded={open} title={repo.webUrl} onclick={() => toggleSection(key, open)}>
    <span class="chev" aria-hidden="true">{open ? '▾' : '▸'}</span>
    <span class="grow">{name} - {repo.path}</span>
  </button>
  {#if open}
    <div class="sub">{provider === 'gitlab' ? 'Merge Request' : 'Pull Request'}</div>
    <MrList {provider} {repo} />
    <div class="sub">{provider === 'gitlab' ? 'Pipeline' : 'Actions'}</div>
    <PipelineList {provider} {repo} />
  {/if}
</div>

<style>
  .sub { padding: 8px 10px 2px; font-size: 10.5px; font-weight: 600; letter-spacing: 0.08em; text-transform: uppercase; color: var(--fg-muted); }
</style>
