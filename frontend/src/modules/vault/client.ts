import { call } from '../../lib/ipc';

export interface VaultField { name: string; hasValue: boolean }

/** Entry seperti yang dikirim daemon: TIDAK PERNAH memuat nilai. */
export interface VaultEntry {
  id: string;
  name: string;
  description: string;
  kind: 'secret' | 'password' | 'token' | 'env' | 'note';
  requireConfirm: boolean;
  confirmRun: boolean;
  fields: VaultField[];
  createdAt: string;
  updatedAt: string;
}

export interface VaultStatus { name: string; subtitle: string; aliases: string[]; encryption: string; strong: boolean }

/** Masukan upsert. Nilai hanya masuk; field kosong = pertahankan yang tersimpan. */
export interface VaultInput {
  id?: string;
  name: string;
  description: string;
  kind: VaultEntry['kind'];
  requireConfirm: boolean;
  confirmRun: boolean;
  fields: Record<string, string>;
  removeFields?: string[];
}

export interface VaultAudit { ts: string; entry: string; actor: string; action: string; result: string }
export interface VaultApproval { id: string; workspaceId: string; entry: string; action: 'get' | 'run'; sessionId: string; createdAt: string }

export const vaultStatus = () => call<VaultStatus>('vault.status');

export async function vaultList(workspaceId: string): Promise<VaultEntry[]> {
  const r = await call<{ entries: VaultEntry[] | null }>('vault.list', { workspaceId });
  return r?.entries ?? [];
}

export const vaultUpsert = (workspaceId: string, input: VaultInput) =>
  call<VaultEntry>('vault.upsert', { workspaceId, ...input });

export const vaultDelete = (workspaceId: string, id: string) => call('vault.delete', { workspaceId, id });

export async function vaultAudit(workspaceId: string, limit = 50): Promise<VaultAudit[]> {
  const r = await call<{ events: VaultAudit[] | null }>('vault.audit', { workspaceId, limit });
  return r?.events ?? [];
}

export async function vaultPendingApprovals(): Promise<VaultApproval[]> {
  const r = await call<{ requests: VaultApproval[] | null }>('vault.approvals.pending');
  return r?.requests ?? [];
}

export const vaultRespond = (id: string, allow: boolean) => call('vault.approvals.respond', { id, allow });

export function errMsg(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}
