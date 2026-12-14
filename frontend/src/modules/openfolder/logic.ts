import { get } from 'svelte/store';
import { pickDirectory } from '../appmenu';
import {
  activeWorkspace,
  addProject,
  createWorkspace,
  openWorkspace,
} from '../../lib/stores';
import { layout } from '../../lib/stores/layout';
import { activeTab, findLeaf } from '../layout/model';
import { pasteToSession, formatDroppedPaths } from '../terminal/paste';
import { dropToThreadInput } from '../thread/input-drop';
import { getZoomPercent } from '../zoom';
import { isMac } from '../../lib/platform';
import { showToast } from './toast-store';
import { remoteActive } from '../remote/host';

export function basename(path: string): string {
  let p = path ?? '';
  while (p.endsWith('/') || p.endsWith('\\')) p = p.slice(0, -1);
  const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'));
  const seg = i >= 0 ? p.slice(i + 1) : p;
  return seg || 'root';
}

export function errMessage(e: unknown): string {
  let m: string;
  if (e instanceof Error) m = e.message;
  else if (typeof e === 'string') m = e;
  else m = 'terjadi kesalahan';
  if (!m) m = 'terjadi kesalahan';
  return m.length > 120 ? m.slice(0, 117) + '...' : m;
}

function normalize(p: string): string {
  let s = p;
  while (s.length > 1 && s.endsWith('/')) s = s.slice(0, -1);
  return s;
}

export function isDuplicate(path: string): boolean {
  const ws = get(activeWorkspace);
  if (!ws) return false;
  const n = normalize(path);
  return ws.projects.some((p) => normalize(p.path) === n);
}

export async function newWorkspaceFromFolder(path: string): Promise<void> {
  const ws = await createWorkspace(basename(path));
  await openWorkspace(ws.id);
  await addProject(path);
}

export async function addFolders(paths: string[]): Promise<void> {
  let ok = 0;
  let dupes = 0;
  const failed: string[] = [];
  let rest = paths;

  if (get(activeWorkspace) === null && paths.length > 0) {
    const first = paths[0];
    rest = paths.slice(1);
    try {
      await newWorkspaceFromFolder(first);
      ok++;
    } catch (e) {
      failed.push(`${basename(first)}: ${errMessage(e)}`);
    }
  }

  for (const path of rest) {
    if (isDuplicate(path)) {
      dupes++;
      continue;
    }
    try {
      await addProject(path);
      ok++;
    } catch (e) {
      failed.push(`${basename(path)}: ${errMessage(e)}`);
    }
  }

  if (failed.length > 0) {
    const prefix = ok > 0 ? `${ok} folder ditambahkan. ` : '';
    showToast(`${prefix}Gagal menambahkan: ${failed.join('; ')}`, 'error');
  } else if (ok > 0 && dupes === 0) {
    showToast(`${ok} folder ditambahkan`);
  } else if (ok > 0) {
    showToast(`${ok} folder ditambahkan, ${dupes} sudah menjadi project`);
  } else if (dupes > 0) {
    showToast(dupes === 1 ? 'Folder sudah menjadi project' : `${dupes} folder sudah menjadi project`);
  }
}

let busy = false;

export async function handleOpenFolder(): Promise<void> {
  if (busy) return;
  busy = true;
  try {
    const p = await pickDirectory();
    if (!p) return;
    await addFolders([p]);
  } catch (e) {
    showToast(errMessage(e), 'error');
  } finally {
    busy = false;
  }
}

export async function handleNewWorkspaceFromFolder(): Promise<void> {
  if (busy) return;
  busy = true;
  try {
    const p = await pickDirectory();
    if (!p) return;
    await newWorkspaceFromFolder(p);
    showToast(`Workspace "${basename(p)}" dibuat`);
  } catch (e) {
    showToast(errMessage(e), 'error');
  } finally {
    busy = false;
  }
}

type DropTarget = { kind: 'terminal'; sessionId: string } | { kind: 'thread'; threadId: string };

function targetOfPane(paneId: string | null | undefined): DropTarget | null {
  if (!paneId) return null;
  const pane = findLeaf(get(layout), paneId);
  if (!pane) return null;
  const tab = activeTab(pane);
  if (tab.kind === 'terminal' && tab.sessionId) return { kind: 'terminal', sessionId: tab.sessionId };
  if (tab.kind === 'thread' && tab.threadId) return { kind: 'thread', threadId: tab.threadId };
  return null;
}

// Tujuan drop di titik jatuh (piksel CSS dari event drop Wails). Di Windows CSS zoom bisa
// membuat koordinat berbeda ruang, jadi coba titik apa adanya lalu dibagi zoom; bila hit-test
// gagal, pakai pane yang sedang fokus.
function dropTargetAt(x: unknown, y: unknown): DropTarget | null {
  if (typeof x === 'number' && typeof y === 'number') {
    const z = getZoomPercent() / 100;
    const points: Array<[number, number]> = [[x, y]];
    if (!isMac && z > 0 && z !== 1) points.push([x / z, y / z]);
    for (const [px, py] of points) {
      const paneId = document.elementFromPoint(px, py)?.closest('[data-pane-id]')?.getAttribute('data-pane-id');
      if (paneId) return targetOfPane(paneId);
    }
  }
  return targetOfPane(get(layout).focusId);
}

export async function handleDropped(p: { paths: string[]; all?: string[]; x?: number; y?: number }): Promise<void> {
  if (remoteActive()) {
    // Path lokal tidak ada di server; jangan tambahkan/ketik path yang menyesatkan.
    showToast('Drag & drop file lokal tidak tersedia saat bekerja di server remote', 'error');
    return;
  }
  // Jatuh di atas pane terminal: ketik path-nya ke terminal (gambar/file untuk Claude Code).
  const all = p?.all ?? [];
  if (all.length > 0) {
    const target = dropTargetAt(p.x, p.y);
    if (target?.kind === 'terminal' && pasteToSession(target.sessionId, formatDroppedPaths(all))) return;
    if (target?.kind === 'thread') {
      if (!dropToThreadInput(target.threadId, formatDroppedPaths(all))) {
        showToast('Tidak bisa menyisipkan path ke kolom pesan thread (thread ditutup?)', 'error');
      }
      return;
    }
  }
  if (busy) return;
  const paths = p?.paths ?? [];
  if (paths.length === 0) {
    showToast('Jatuhkan file ke terminal atau kolom pesan thread; hanya folder yang bisa ditambahkan sebagai project', 'error');
    return;
  }
  busy = true;
  try {
    await addFolders(paths);
  } catch (e) {
    showToast(errMessage(e), 'error');
  } finally {
    busy = false;
  }
}
