import { browse, type BrowseItem, type DbConn } from './client';
import { encodeTarget, type Target } from './target';
import { layout } from '../../lib/stores/layout';
import type { NewLeaf } from '../layout/model';

// 'db' didaftarkan lewat registerPaneKind; union PaneKind di model.ts sengaja tidak diubah (file bersama).
const DB_KIND = 'db' as unknown as NewLeaf['kind'];

export type Glyph = 'database' | 'schema' | 'table' | 'view' | 'column' | 'collection' | 'key' | 'redisdb';

export interface TNode {
  id: string;
  label: string;
  glyph: Glyph;
  sub?: string; // teks kecil di kanan (tipe kolom, estimasi baris, ...)
  tags?: string[]; // chip kecil (PK, NULL, ...)
  muted?: boolean;
  branch: boolean;
  load?: () => Promise<TNode[]>;
  open?: () => void; // klik pada label membuka data
  redisDb?: string; // cabang khusus: daftar key Redis
}

export function openTarget(conn: DbConn, t: Target, title: string): void {
  layout.openPane({ kind: DB_KIND, sourceId: conn.id, viewId: encodeTarget(t), title });
}

export function openQuery(conn: DbConn, database?: string): void {
  const base = conn.kind === 'redis' ? 'Konsol' : 'Query';
  openTarget(conn, { t: 'query', database }, `${base}: ${conn.name}`);
}

const fmtEst = (n: unknown) => (typeof n === 'number' && n >= 0 ? `~${n.toLocaleString('id-ID')}` : undefined);

function columnNode(parent: string, it: BrowseItem): TNode {
  const m = it.meta ?? {};
  const tags: string[] = [];
  const key = String(m.key ?? '');
  if (key.includes('PRI')) tags.push('PK');
  else if (key.includes('UNI')) tags.push('UNIQUE');
  else if (key.includes('IDX')) tags.push('IDX');
  if (m.nullable) tags.push('NULL');
  return { id: `${parent}/c:${it.name}`, label: it.name, glyph: 'column', sub: String(m.type ?? ''), tags, branch: false };
}

/** Anak tingkat pertama sebuah koneksi. */
export async function rootNodes(conn: DbConn): Promise<TNode[]> {
  const base = `conn:${conn.id}`;
  const r = await browse(conn.id, { op: 'databases' });
  switch (conn.kind) {
    case 'postgres':
    case 'cockroachdb':
    case 'sqlserver':
      return r.items.map((d) => ({
        id: `${base}/d:${d.name}`,
        label: d.name,
        glyph: 'database' as Glyph,
        branch: true,
        load: () => pgSchemas(conn, `${base}/d:${d.name}`, d.name),
      }));
    case 'mysql':
    case 'mariadb':
    case 'tidb':
    case 'sqlite':
      return r.items.map((d) => ({
        id: `${base}/d:${d.name}`,
        label: d.name,
        glyph: 'database' as Glyph,
        muted: !!d.meta?.system,
        branch: true,
        load: () => sqlTables(conn, `${base}/d:${d.name}`, d.name),
      }));
    case 'oracle':
      // Oracle tidak punya tingkat database: akar pohon adalah schema (user).
      return r.items.map((s) => ({
        id: `${base}/s:${s.name}`,
        label: s.name,
        glyph: 'schema' as Glyph,
        muted: !!s.meta?.system,
        branch: true,
        load: () => sqlTables(conn, `${base}/s:${s.name}`, '', s.name),
      }));
    case 'mongodb':
      return r.items.map((d) => ({
        id: `${base}/d:${d.name}`,
        label: d.name,
        glyph: 'database' as Glyph,
        muted: !!d.meta?.system,
        branch: true,
        load: () => mongoCollections(conn, `${base}/d:${d.name}`, d.name),
      }));
    case 'redis':
      return r.items.map((d) => ({
        id: `${base}/r:${d.name}`,
        label: `db${d.name}`,
        glyph: 'redisdb' as Glyph,
        sub: Number(d.meta?.keys ?? 0) > 0 ? `${d.meta?.keys} key` : '',
        muted: Number(d.meta?.keys ?? 0) === 0,
        branch: true,
        redisDb: d.name,
      }));
  }
}

async function pgSchemas(conn: DbConn, parent: string, database: string): Promise<TNode[]> {
  const r = await browse(conn.id, { op: 'schemas', database });
  return r.items.map((s) => ({
    id: `${parent}/s:${s.name}`,
    label: s.name,
    glyph: 'schema' as Glyph,
    muted: !!s.meta?.system,
    branch: true,
    load: () => sqlTables(conn, `${parent}/s:${s.name}`, database, s.name),
  }));
}

async function sqlTables(conn: DbConn, parent: string, database: string, schema?: string): Promise<TNode[]> {
  const r = await browse(conn.id, { op: 'tables', database, schema });
  const nodes: TNode[] = r.items.map((t) => {
    const target: Target = { t: 'table', database, schema, table: t.name };
    return {
      id: `${parent}/t:${t.name}`,
      label: t.name,
      glyph: (t.kind === 'view' ? 'view' : 'table') as Glyph,
      sub: fmtEst(t.meta?.estRows),
      branch: true,
      open: () => openTarget(conn, target, t.name),
      load: async () => {
        const c = await browse(conn.id, { op: 'columns', database, schema, table: t.name });
        return c.items.map((it) => columnNode(`${parent}/t:${t.name}`, it));
      },
    };
  });
  if (r.truncated) nodes.push({ id: `${parent}/more`, label: 'daftar dipotong (terlalu banyak tabel)', glyph: 'table', muted: true, branch: false });
  return nodes;
}

async function mongoCollections(conn: DbConn, parent: string, database: string): Promise<TNode[]> {
  const r = await browse(conn.id, { op: 'collections', database });
  return r.items.map((c) => ({
    id: `${parent}/c:${c.name}`,
    label: c.name,
    glyph: 'collection' as Glyph,
    sub: fmtEst(c.meta?.estCount),
    branch: false,
    open: () => openTarget(conn, { t: 'collection', database, collection: c.name }, c.name),
  }));
}
