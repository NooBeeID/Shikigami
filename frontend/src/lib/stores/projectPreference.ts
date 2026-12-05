import type { Workspace } from './types';

type PreferenceStorage = Pick<Storage, 'getItem' | 'setItem'>;
const key = (workspaceId: string) => `shikigami.activeProject.${workspaceId}`;

function availableStorage(): PreferenceStorage | undefined {
  try { return typeof localStorage === 'undefined' ? undefined : localStorage; }
  catch { return undefined; }
}

export function resolveProjectId(workspace: Workspace | null | undefined, storage = availableStorage()): string | null {
  if (!workspace?.projects?.length) return null;
  let preferred: string | null = null;
  try { preferred = storage?.getItem(key(workspace.id)) ?? null; } catch { /* storage may be disabled */ }
  return workspace.projects.find((p) => p.id === preferred)?.id ?? workspace.projects[0].id;
}

export function rememberProjectId(workspaceId: string, projectId: string, storage = availableStorage()): void {
  try { storage?.setItem(key(workspaceId), projectId); } catch { /* keep in-memory selection */ }
}
