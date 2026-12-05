<script lang="ts">
  import { workspaces, activeWorkspaceId, activeWorkspace, sessions, selectWorkspace } from '../../lib/stores';
  import { errMessage } from '../workspace/errors';

  let { onerror }: { onerror: (msg: string) => void } = $props();

  let open = $state(false);
  let root: HTMLElement | undefined = $state();

  const projectCount = $derived($activeWorkspace?.projects.length ?? 0);
  const sessionCount = $derived($sessions.filter((s) => s.workspaceId === $activeWorkspaceId).length);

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

  async function pick(id: string) {
    open = false;
    try {
      await selectWorkspace(id);
    } catch (e) {
      onerror(errMessage(e));
    }
  }
</script>

<div class="wrap" bind:this={root}>
  <button type="button" class="head" aria-haspopup="listbox" aria-expanded={open} onclick={() => (open = !open)}>
    <span class="avatar" aria-hidden="true">{($activeWorkspace?.name ?? '?').slice(0, 1).toUpperCase()}</span>
    <span class="text">
      <span class="name">{$activeWorkspace?.name ?? 'Tanpa workspace'}</span>
      <span class="sub">{projectCount} project · {sessionCount} sesi</span>
    </span>
    <span class="chev" aria-hidden="true">▾</span>
  </button>
  {#if open}
    <ul class="menu sb-menu" role="listbox">
      {#each $workspaces as w (w.id)}
        <li role="option" aria-selected={w.id === $activeWorkspaceId}>
          <button type="button" class="sb-menu-item" class:active={w.id === $activeWorkspaceId} onclick={() => pick(w.id)}>
            <span class="mark">{w.id === $activeWorkspaceId ? '✓' : ''}</span>{w.name}
          </button>
        </li>
      {:else}
        <li class="empty">Belum ada workspace</li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .wrap { position: relative; min-width: 0; padding: 0 10px 6px; }
  .head { display: flex; align-items: center; gap: 10px; width: 100%; text-align: left; font: inherit; color: var(--fg); background: var(--bg); border: 1px solid var(--border); border-radius: 8px; padding: 8px 10px; cursor: pointer; }
  .head:hover { background: var(--bg-hover); }
  .head[aria-expanded='true'] { border-color: var(--accent); }
  .avatar { flex: none; display: grid; place-items: center; width: 28px; height: 28px; font-size: 13px; font-weight: 700; color: #fff; background: var(--accent); border-radius: 7px; }
  .text { display: flex; flex-direction: column; min-width: 0; flex: 1; line-height: 1.25; }
  .name { font-weight: 600; font-size: 13.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub { font-size: 11.5px; color: var(--fg-muted); }
  .chev { color: var(--fg-muted); font-size: 11px; flex: none; }
  .menu { position: absolute; top: 100%; left: 10px; right: 10px; margin-top: 2px; max-height: 240px; overflow: auto; list-style: none; }
  .menu button { justify-content: flex-start; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .menu button.active { color: var(--accent); font-weight: 600; }
  .mark { display: inline-block; width: 12px; flex: none; }
  .empty { padding: 6px 8px; font-size: 12.5px; color: var(--fg-muted); }
</style>
