<script lang="ts">
  import type { Provider, Repo } from './client';
  import { gitState, refreshRepos, reposFor, repoKey, type GitState } from './store';
  import { openSettings } from '../settings';
  import ProjectSection from './ProjectSection.svelte';

  let { provider }: { provider: Provider } = $props();

  let st = $state<GitState>({ status: 'loading' });
  let repos = $state<Repo[]>([]);

  $effect(() => gitState.subscribe((v) => { st = v; }));
  $effect(() => reposFor(provider).subscribe((v) => { repos = v; }));

  function reload() {
    if (repos.length === 0) gitState.set({ status: 'loading' });
    void refreshRepos();
  }

  let label = $derived(provider === 'gitlab' ? 'GitLab' : 'GitHub');
  let errTitle = $derived.by(() => {
    if (st.status !== 'error') return '';
    switch (st.code) {
      case 'cli_missing': return st.message || `${provider === 'gitlab' ? 'glab' : 'gh'} belum terpasang`;
      case 'not_logged_in': return 'Belum login';
      case 'permission': return 'Izin kurang';
      case 'timeout': return 'Waktu habis';
      default: return st.message || 'Terjadi galat';
    }
  });
  let needSettings = $derived(st.status === 'error' && (st.code === 'cli_missing' || st.code === 'not_logged_in'));
</script>

<section class="git sb-panel" aria-label={label}>
  <div class="sb-head">
    <span class="sb-title">{label}</span>
    <button class="sb-icon" type="button" title="Segarkan" aria-label="Segarkan" onclick={reload}>&#8635;</button>
  </div>
  <div class="sb-scroll">
    {#if st.status === 'loading' && repos.length === 0}
      <p class="sb-empty">Memuat repo...</p>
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
    {#if st.status === 'ready' && repos.length === 0}
      <p class="sb-empty">Tidak ada project dengan remote {label} di workspace ini</p>
    {/if}
    {#each repos as repo, i (repoKey(repo))}
      <ProjectSection {provider} {repo} index={i} />
    {/each}
    <p class="sb-empty foot">Bila daftar belum muncul, pastikan CLI sudah login di Pengaturan &gt; Connector.</p>
  </div>
</section>

<style>
  .git { color: var(--fg); }
  .acts { display: flex; gap: 6px; flex-wrap: wrap; }
  .foot { font-size: 11.5px; margin-top: 10px; opacity: 0.8; }
</style>
