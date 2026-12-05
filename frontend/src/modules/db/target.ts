import { QuoteIdent } from './format';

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

export function selectAll(kind: 'postgres' | 'mysql', schema: string | undefined, table: string, limit: number): string {
  const q = QuoteIdent(kind);
  const name = kind === 'postgres' && schema ? `${q(schema)}.${q(table)}` : q(table);
  return `SELECT * FROM ${name} LIMIT ${limit}`;
}
