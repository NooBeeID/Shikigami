import { dialectOf, quoteIdentFor } from './dialect';

export interface TableRef { database?: string; schema?: string; name: string; view?: boolean }

/** Nama tabel terkualifikasi menurut dialek (schema.tabel bila dialek mengenal schema). */
export function tableName(kind: string, t: TableRef): string {
  const d = dialectOf(kind);
  const q = quoteIdentFor(d);
  if ((d === 'postgres' || d === 'sqlserver' || d === 'oracle') && t.schema) return `${q(t.schema)}.${q(t.name)}`;
  return q(t.name);
}

function limited(kind: string, t: TableRef, cols: string, n: number): string {
  const d = dialectOf(kind);
  const name = tableName(kind, t);
  if (d === 'sqlserver') return `SELECT TOP ${n} ${cols}\nFROM ${name}`;
  if (d === 'oracle') return `SELECT ${cols}\nFROM ${name}\nWHERE ROWNUM <= ${n}`;
  return `SELECT ${cols}\nFROM ${name}\nLIMIT ${n}`;
}

export const selectRows = (kind: string, t: TableRef, n: number): string => limited(kind, t, '*', n);

export function selectColumns(kind: string, t: TableRef, cols: string[], n: number): string {
  const q = quoteIdentFor(dialectOf(kind));
  return limited(kind, t, cols.length ? cols.map(q).join(', ') : '*', n);
}

export const countRows = (kind: string, t: TableRef): string => `SELECT COUNT(*) AS total\nFROM ${tableName(kind, t)}`;

// Template tulis memakai placeholder <...> yang sengaja bukan SQL valid: bila dijalankan tanpa
// diisi, server menolaknya, jadi tidak ada UPDATE/DELETE tanpa kondisi yang lolos tidak sengaja.

export function insertTemplate(kind: string, t: TableRef, cols: string[]): string {
  const q = quoteIdentFor(dialectOf(kind));
  if (!cols.length) return `INSERT INTO ${tableName(kind, t)}\nVALUES (<nilai>)`;
  return `INSERT INTO ${tableName(kind, t)} (${cols.map(q).join(', ')})\nVALUES (${cols.map((c) => `<${c}>`).join(', ')})`;
}

export function updateTemplate(kind: string, t: TableRef, cols: string[], pk: string[]): string {
  const q = quoteIdentFor(dialectOf(kind));
  const set = cols.length ? cols.filter((c) => !pk.includes(c)).map((c) => `${q(c)} = <${c}>`).join(',\n    ') : `<kolom> = <nilai>`;
  const where = pk.length ? pk.map((c) => `${q(c)} = <${c}>`).join(' AND ') : '<kondisi>';
  return `UPDATE ${tableName(kind, t)}\nSET ${set || '<kolom> = <nilai>'}\nWHERE ${where}`;
}

export function deleteTemplate(kind: string, t: TableRef, pk: string[]): string {
  const q = quoteIdentFor(dialectOf(kind));
  const where = pk.length ? pk.map((c) => `${q(c)} = <${c}>`).join(' AND ') : '<kondisi>';
  return `DELETE FROM ${tableName(kind, t)}\nWHERE ${where}`;
}
