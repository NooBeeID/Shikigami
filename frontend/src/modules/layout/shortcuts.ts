import { get } from 'svelte/store';
import { call } from '../../lib/ipc';
import { isMac, matchMod } from '../../lib/platform';
import { layout, type LayoutStore } from '../../lib/stores/layout';
import { sessions, createSession } from '../../lib/stores/sessions';
import { activeWorkspace } from '../../lib/stores/workspaces';
import type { Session } from '../../lib/stores/types';
import { sessionTitle } from '../shell';
import { activeTab, findLeaf, type NewLeaf } from './model';

// Mencegah Cmd+D beruntun membuat banyak sesi.
let inflight = false;

export async function splitPaneWithNewSession(
  paneId: string,
  dir: 'h' | 'v',
  store: LayoutStore = layout,
): Promise<void> {
  if (inflight) return;
  const pane = findLeaf(get(store), paneId);
  if (!pane) return;
  const src = activeTab(pane);
  if (src.kind !== 'terminal') return;
  if (!get(activeWorkspace)) return;
  const providerId =
    src.provider ?? get(sessions).find((s) => s.id === src.sessionId)?.providerId;
  // Split dari sesi ber-preset memakai preset yang sama (binary/argumen/env tetap).
  const presetId = get(sessions).find((s) => s.id === src.sessionId)?.presetId;
  if (!providerId) {
    console.error('[layout] provider pane tidak diketahui');
    return;
  }
  inflight = true;
  try {
    let s: Session;
    const ws = get(activeWorkspace);
    const project = ws?.projects?.find((p) => p.id === src.projectId);
    if (ws && project) {
      s = await call<Session>('session.create', {
        workspaceId: ws.id,
        projectId: project.id,
        cwd: project.path,
        providerId,
        ...(presetId ? { presetId } : {}),
      });
      sessions.update((l) => (l.some((x) => x.id === s.id) ? l : [...l, s]));
    } else {
      s = await createSession(providerId, presetId);
    }
    const nl: NewLeaf = {
      kind: 'terminal',
      sessionId: s.id,
      projectId: s.projectId,
      provider: s.providerId,
      title: sessionTitle(s.id),
    };
    if (get(store).maximizedId) store.restore();
    if (findLeaf(get(store), paneId)) store.splitPane(paneId, dir, nl, 'after');
    else store.openPane(nl);
  } catch (err) {
    console.error('[layout] gagal membuat sesi split:', err);
  } finally {
    inflight = false;
  }
}

export async function splitFocused(dir: 'h' | 'v', store: LayoutStore = layout): Promise<void> {
  const id = get(store).focusId;
  if (!id) return;
  await splitPaneWithNewSession(id, dir, store);
}

export function installLayoutShortcuts(store: LayoutStore = layout): () => void {
  function onKeyDown(e: KeyboardEvent) {
    const horizontal = matchMod(e, 'KeyD');
    const vertical = matchMod(e, 'KeyD', isMac ? 'shift' : 'alt');
    if (!horizontal && !vertical) return;
    const t = e.target as HTMLElement | null;
    if (
      t &&
      !t.closest?.('.xterm-helper-textarea') &&
      (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable)
    )
      return;
    e.preventDefault();
    e.stopPropagation();
    if (e.repeat) return;
    void splitFocused(vertical ? 'v' : 'h', store);
  }
  window.addEventListener('keydown', onKeyDown, true);
  return () => window.removeEventListener('keydown', onKeyDown, true);
}
