import { call } from '../../lib/ipc';
import { dialectOf, type Dialect } from './dialect';

export type DbKind = 'postgres' | 'mysql' | 'mariadb' | 'tidb' | 'cockroachdb' | 'sqlserver' | 'oracle' | 'sqlite' | 'mongodb' | 'redis';

/** Jenis yang memakai editor SQL. */
export type SqlKind = Exclude<DbKind, 'mongodb' | 'redis'>;
export const isSqlKind = (k: DbKind): k is SqlKind => k !== 'mongodb' && k !== 'redis';

/** Dialek SQL; anggota keluarga mengikuti induknya (MariaDB/TiDB = MySQL, CockroachDB = PostgreSQL). */
export type { Dialect } from './dialect';
export const dialect = (k: SqlKind): Dialect => dialectOf(k);

export const KIND_LABEL: Record<DbKind, string> = {
  postgres: 'PostgreSQL',
  mysql: 'MySQL',
  mariadb: 'MariaDB',
  tidb: 'TiDB',
  cockroachdb: 'CockroachDB',
  sqlite: 'SQLite',
  sqlserver: 'SQL Server',
  oracle: 'Oracle',
  mongodb: 'MongoDB',
  redis: 'Redis',
};
export const KIND_SHORT: Record<DbKind, string> = { postgres: 'PG', mysql: 'MY', mariadb: 'MA', tidb: 'TI', cockroachdb: 'CR', sqlite: 'SL', sqlserver: 'MS', oracle: 'OR', mongodb: 'MG', redis: 'RD' };
export const DEFAULT_PORT: Record<DbKind, number> = { postgres: 5432, mysql: 3306, mariadb: 3306, tidb: 4000, cockroachdb: 26257, sqlite: 0, sqlserver: 1433, oracle: 1521, mongodb: 27017, redis: 6379 };

/** Koneksi seperti yang dikirim daemon: tanpa password/URI mentah. */
export interface DbConn {
  id: string;
  name: string;
  kind: DbKind;
  host?: string;
  port?: number;
  user?: string;
  database?: string;
  tls: boolean;
  tlsSkipVerify: boolean;
  hasPassword: boolean;
  hasUri: boolean;
  uriPreview?: string;
  readOnly: boolean;
  rowLimit: number;
  timeoutSec: number;
}

/** Masukan upsert/test. password/uri kosong = pertahankan yang tersimpan. */
export interface ConnInput {
  id?: string;
  name: string;
  kind: DbKind;
  host?: string;
  port?: number;
  user?: string;
  password?: string;
  database?: string;
  tls?: boolean;
  tlsSkipVerify?: boolean;
  uri?: string;
  readOnly?: boolean;
  rowLimit?: number;
  timeoutSec?: number;
  clearPassword?: boolean;
  clearUri?: boolean;
}

export interface TestResult { ok: boolean; message: string; info?: string; latencyMs: number }

export interface BrowseItem { name: string; kind: string; meta?: Record<string, any> }
export interface BrowseResult { items: BrowseItem[]; nextCursor?: string; truncated?: boolean }
export interface BrowseReq {
  op: 'databases' | 'schemas' | 'tables' | 'columns' | 'collections' | 'keys' | 'value';
  database?: string;
  schema?: string;
  table?: string;
  pattern?: string;
  cursor?: string;
  count?: number;
}

export interface MongoQuery {
  collection: string;
  mode?: 'find' | 'aggregate';
  filter?: string;
  projection?: string;
  sort?: string;
  skip?: number;
  pipeline?: string;
}
export interface QueryReq {
  connectionId: string;
  database?: string;
  text?: string;
  mongo?: MongoQuery;
  limit?: number;
  queryId?: string;
}
export type Cell = string | number | boolean | null;
export interface QueryResult {
  kind: 'table' | 'docs' | 'redis' | 'status';
  columns?: { name: string; type?: string }[];
  rows?: Cell[][];
  docs?: string[]; // JSON mentah per dokumen (RawMessage dikirim sebagai objek; lihat runQuery)
  value?: any;
  rowCount: number;
  truncated?: boolean;
  truncReason?: string;
  affected?: number;
  message?: string;
  durationMs: number;
}
export interface HistoryEntry { at: number; text: string; ok: boolean; durationMs: number; database?: string }

/** Pesan galat tanpa sufiks "(kode -32003)" dari IPC. */
export function errMsg(e: unknown): string {
  const s = e instanceof Error ? e.message : String(e);
  return s.replace(/\s*\(kode -?\d+\)\s*$/, '');
}

export async function listConnections(): Promise<DbConn[]> {
  const r = await call<{ connections: DbConn[] | null }>('db.connections.list');
  return r?.connections ?? [];
}
export const upsertConnection = (c: ConnInput) => call<DbConn>('db.connections.upsert', c);
export const deleteConnection = (id: string) => call('db.connections.delete', { id });
export const testConnection = (c: ConnInput) => call<TestResult>('db.connections.test', c);
/** Uji koneksi tersimpan apa adanya (hanya id). */
export const testStored = (id: string) => call<TestResult>('db.connections.test', { id });

export async function splitSql(connectionId: string, text: string): Promise<string[]> {
  const r = await call<{ statements: string[] | null }>('db.split', { connectionId, text });
  return r?.statements ?? [];
}

export function browse(connectionId: string, req: BrowseReq): Promise<BrowseResult> {
  return call<BrowseResult>('db.browse', { connectionId, ...req });
}

export async function runQuery(req: QueryReq): Promise<QueryResult> {
  const r = await call<any>('db.query', req);
  if (r && r.kind === 'docs') r.docs = (r.docs ?? []).map((d: unknown) => (typeof d === 'string' ? d : JSON.stringify(d)));
  return r as QueryResult;
}
export const cancelQuery = (queryId: string) => call('db.query.cancel', { queryId });

export async function historyList(connectionId: string): Promise<HistoryEntry[]> {
  const r = await call<{ entries: HistoryEntry[] | null }>('db.history.list', { connectionId });
  return r?.entries ?? [];
}
export const historyClear = (connectionId: string) => call('db.history.clear', { connectionId });

let qseq = 0;
export function newQueryId(): string {
  return `q${Date.now().toString(36)}${(qseq++).toString(36)}${Math.random().toString(36).slice(2, 6)}`;
}
