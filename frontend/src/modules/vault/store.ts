import { get, writable } from 'svelte/store';
import { activeWorkspaceId } from '../../lib/stores';
import { inWails, onEvent } from '../../lib/ipc';
import { vaultList, vaultPendingApprovals, vaultStatus, type VaultApproval, type VaultEntry, type VaultStatus } from './client';

export const vaultEntries = writable<VaultEntry[]>([]);
export const vaultError = writable<string | null>(null);
export const vaultInfo = writable<VaultStatus | null>(null);
export const approvals = writable<VaultApproval[]>([]);

export async function loadVault(): Promise<void> {
  const ws = get(activeWorkspaceId);
  if (!ws) {
    vaultEntries.set([]);
    return;
  }
  try {
    const l = await vaultList(ws);
    if (get(activeWorkspaceId) === ws) vaultEntries.set(l);
    vaultError.set(null);
  } catch (e) {
    vaultError.set(e instanceof Error ? e.message : String(e));
  }
}

async function loadApprovals(): Promise<void> {
  try {
    approvals.set(await vaultPendingApprovals());
  } catch {
    // abaikan; event berikutnya mencoba lagi
  }
}

let started = false;
/** Muat entry + status dan ikuti event (idempoten). */
export function startVault(): void {
  if (started || !inWails) return;
  started = true;
  void loadVault();
  void loadApprovals();
  void vaultStatus().then((s) => vaultInfo.set(s)).catch(() => {});
  activeWorkspaceId.subscribe(() => void loadVault());
  onEvent('vault.changed', () => void loadVault());
  onEvent('vault.approval', () => void loadApprovals());
}
