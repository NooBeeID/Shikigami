import { QuoteIdent } from './format';
import type { SqlKind } from './client';

/** Konten tab pane 'db' (disimpan sebagai JSON di Tab.viewId). */
export type Target =
  | { t: 'query'; database?: string }
  | { t: 'table'; database?: string; schema?: string; table: string }
  | { t: 'collection'; database: string; collection: string }
  | { t: 'key'; db: string; key: string };

export function encodeTarget(t: Target): string {
  return JSON.stringify(t);
}

export function decodeTarget(s: string | undefined): Target {
  if (!s) return { t: 'query' };
  try {
    const o = JSON.parse(s);
    if (o && typeof o === 'object' && typeof o.t === 'string') return o as Target;
  } catch {
    /* abaikan */
  }
  return { t: 'query' };
}

export function selectAll(kind: SqlKind, schema: string | undefined, table: string, limit: number): string {
  const q = QuoteIdent(kind);
  const name = kind !== 'mysql' && schema ? `${q(schema)}.${q(table)}` : q(table);
  if (kind === 'sqlserver') return `SELECT TOP ${limit} * FROM ${name}`;
  if (kind === 'oracle') return `SELECT * FROM ${name} WHERE ROWNUM <= ${limit}`;
  return `SELECT * FROM ${name} LIMIT ${limit}`;
}
