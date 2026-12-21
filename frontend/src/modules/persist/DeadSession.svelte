<script lang="ts">
  import type { Tab, Node } from '../layout/model';
  import { call } from '../../lib/ipc';
  import { sessions } from '../../lib/stores/sessions';
  import { workspaces, activeWorkspaceId } from '../../lib/stores/workspaces';
  import type { Session } from '../../lib/stores/types';
  import { layout } from '../../lib/stores/layout';

  let { tab, paneId, onRestarted }: { tab: Tab; paneId: string; onRestarted?: (newSessionId: string) => void } = $props();

  let busy = $state(false);
  let error = $state<string | null>(null);

  const project = $derived(
    $workspaces.find((w) => w.id === $activeWorkspaceId)?.projects?.find((p) => p.id === tab.projectId) ?? null,
  );
  const providerLabel = $derived(tab.provider ?? 'tidak diketahui');
  const missingProject = $derived(!tab.projectId || !project);
  const canResume = $derived(tab.provider === 'claude' && !!tab.providerSessionId);
  const canRestart = $derived(!busy && !missingProject && !!tab.provider && !!$activeWorkspaceId);

  // Ganti sessionId tab target di dalam pane target; found.v true bila tab ditemukan.
  function replaceSessionId(node: Node | null, paneId: string, tabId: string, newId: string, providerSessionId: string | undefined, found: { v: boolean }): Node | null {
    if (!node) return null;
    if (node.type === 'pane') {
      if (node.id !== paneId) return node;
      return {
        ...node,
        tabs: node.tabs.map((t) => {
          if (t.id !== tabId) return t;
          found.v = true;
          return { ...t, sessionId: newId, ...(providerSessionId ? { providerSessionId } : {}) };
        }),
      };
    }
    return {
      ...node,
      a: replaceSessionId(node.a, paneId, tabId, newId, providerSessionId, found)!,
      b: replaceSessionId(node.b, paneId, tabId, newId, providerSessionId, found)!,
    };
  }

  async function restart(fresh = false) {
    if (!canRestart) return;
    const wsId = $activeWorkspaceId;
    const p = project;
    const providerId = tab.provider;
    if (!wsId || !p || !providerId) return;
    busy = true;
    error = null;
    try {
      const s = await call<Session>('session.create', {
        workspaceId: wsId,
        projectId: p.id,
        cwd: p.path,
        providerId,
        ...(tab.presetId ? { presetId: tab.presetId } : {}),
        ...(canResume && !fresh ? { providerSessionId: tab.providerSessionId, resume: true } : {}),
      });
      sessions.update((l) => (l.some((x) => x.id === s.id) ? l : [...l, s]));
      const doc = layout.serialize();
      const found = { v: false };
      doc.root = replaceSessionId(doc.root, paneId, tab.id, s.id, s.providerSessionId, found);
      if (found.v) layout.hydrate(doc);
      onRestarted?.(s.id);
    } catch (e) {
      error = (e instanceof Error ? e.message : String(e)) || 'Gagal memulai sesi';
    } finally {
      busy = false;
    }
  }
</script>

{#if tab.kind === 'terminal'}
  <div class="dead" role="alert">
    <div class="card">
      <div class="title">Sesi berakhir</div>
      <div class="info">
        <span>Project: {project ? project.name : 'tidak diketahui'}</span>
        <span>Provider: {providerLabel}</span>
      </div>
      {#if missingProject}
        <div class="note">Project tidak ditemukan</div>
      {/if}
      {#if error}
        <div class="err">{error}</div>
      {/if}
      <button type="button" disabled={!canRestart} onclick={() => restart(false)}>
        {busy ? 'Memulai...' : error ? 'Coba lagi' : canResume ? 'Lanjutkan sesi' : 'Mulai ulang'}
      </button>
      {#if canResume}
        <button type="button" class="secondary" disabled={!canRestart} onclick={() => restart(true)}>Sesi baru</button>
      {/if}
    </div>
  </div>
{/if}

<style>
  .dead {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    background: var(--bg, #1e1e1e);
    color: var(--fg, #ddd);
    z-index: 5;
  }
  .card {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 16px 20px;
    border: 1px solid var(--border, #444);
    background: var(--bg-elev, #252526);
    border-radius: 6px;
    text-align: center;
  }
  .title { font-weight: 600; }
  .info { display: flex; flex-direction: column; gap: 2px; font-size: 14px; color: var(--fg-muted, #999); }
  .note, .err { color: var(--danger, #f44); font-size: 14px; }
  button {
    border: 1px solid var(--accent, #4a9eff);
    background: var(--accent, #4a9eff);
    color: var(--bg, #1e1e1e);
    border-radius: 4px;
    padding: 6px 12px;
    cursor: pointer;
  }
  button:hover:not(:disabled) { background: var(--bg-hover, #333); color: var(--fg, #ddd); }
  button.secondary { background: transparent; color: var(--fg, #ddd); border-color: var(--border, #444); }
  button:disabled { opacity: 0.5; cursor: not-allowed; }
</style>
