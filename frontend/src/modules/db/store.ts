import { writable } from 'svelte/store';
import { inWails, onEvent } from '../../lib/ipc';
import { listConnections, type DbConn } from './client';

export const connections = writable<DbConn[]>([]);
export const connectionsError = writable<string | null>(null);

export async function loadConnections(): Promise<void> {
  try {
    connections.set(await listConnections());
    connectionsError.set(null);
  } catch (e) {
    connectionsError.set(e instanceof Error ? e.message : String(e));
  }
}

let started = false;
/** Muat daftar koneksi dan ikuti event perubahan (idempoten). */
export function startConnections(): void {
  if (started || !inWails) return;
  started = true;
  void loadConnections();
  onEvent('db.connections.changed', () => void loadConnections());
}
