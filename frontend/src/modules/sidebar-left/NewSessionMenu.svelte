<script lang="ts">
  import { activeWorkspace, activeProjectId, providers } from '../../lib/stores';
  import { createAndOpenSession, openFolder } from '../shell';
  import { errMessage } from '../workspace/errors';

  let { onerror }: { onerror: (msg: string) => void } = $props();

  let open = $state(false);
  let busy = $state(false);
  let selectedProjectId = $state('');
  let root: HTMLElement | undefined = $state();

  const noWorkspace = $derived(!$activeWorkspace);
  const projects = $derived($activeWorkspace?.projects ?? []);

  // Tanpa workspace popup tidak boleh terbuka.
  $effect(() => {
    if (noWorkspace) open = false;
  });

  $effect(() => {
    if (!open) return;
    selectedProjectId = projects.some((p) => p.id === $activeProjectId) ? $activeProjectId! : (projects[0]?.id ?? '');
  });

  $effect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      if (root && !root.contains(e.target as Node)) open = false;
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') open = false;
    };
    window.addEventListener('pointerdown', onDown);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('pointerdown', onDown);
      window.removeEventListener('keydown', onKey);
    };
  });

  async function start(providerId: string) {
    if (busy || noWorkspace) return;
    busy = true;
    try {
      await createAndOpenSession(providerId, selectedProjectId || undefined);
      open = false;
    } catch (e) {
      onerror(errMessage(e));
    } finally {
      busy = false;
    }
  }
</script>

<div class="wrap" bind:this={root}>
  {#if open && !noWorkspace}
    <div class="pop sb-menu">
      {#if projects.length === 0}
        <div class="dim">Belum ada project</div>
        <button type="button" class="sb-menu-item" onclick={() => { openFolder(); open = false; }}>Open Folder…</button>
      {:else}
        <label class="sb-menu-label" for="ns-project">Project</label>
        <select id="ns-project" bind:value={selectedProjectId} disabled={busy}>
          {#each projects as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
        </select>
        <div class="sb-menu-label">Provider</div>
        {#each $providers as p (p.id)}
          <button type="button" class="sb-menu-item" disabled={busy || p.available === false} title={p.available === false ? 'Tidak tersedia' : p.name} onclick={() => start(p.id)}>{p.name}</button>
        {/each}
      {/if}
    </div>
  {/if}
  <button type="button" class="sb-btn primary block" aria-haspopup="menu" aria-expanded={open} disabled={noWorkspace} title={noWorkspace ? 'Buka atau buat workspace dulu' : undefined} onclick={() => (open = !open)}><span aria-hidden="true">＋</span> Sesi baru</button>
</div>

<style>
  .wrap { position: relative; padding: 10px; border-top: 1px solid var(--border); }
  .pop { position: absolute; bottom: 100%; left: 10px; right: 10px; margin-bottom: 4px; max-height: 320px; overflow: auto; }
  .dim { font-size: 12.5px; color: var(--fg-muted); padding: 6px 8px; }
  select { font: inherit; font-size: 13px; min-width: 0; margin: 2px 4px 4px; color: var(--fg); background: var(--bg); border: 1px solid var(--border); border-radius: 6px; padding: 5px 8px; }
  select:focus-visible { outline: 2px solid var(--accent); outline-offset: -1px; }
</style>
