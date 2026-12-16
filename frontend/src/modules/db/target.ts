import { QuoteIdent } from './format';
import { dialect, type SqlKind } from './client';

/** Konten tab pane 'db' (disimpan sebagai JSON di Tab.viewId). */
export type Target =
  // sql/autorun: editor terisi (menu klik kanan tabel); n: pembeda agar tiap aksi membuka tab baru.
  | { t: 'query'; database?: string; sql?: string; autorun?: boolean; n?: number }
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
  const d = dialect(kind);
  const name = (d === 'postgres' || d === 'sqlserver' || d === 'oracle') && schema ? `${q(schema)}.${q(table)}` : q(table);
  if (d === 'sqlserver') return `SELECT TOP ${limit} * FROM ${name}`;
  if (d === 'oracle') return `SELECT * FROM ${name} WHERE ROWNUM <= ${limit}`;
  return `SELECT * FROM ${name} LIMIT ${limit}`;
}
