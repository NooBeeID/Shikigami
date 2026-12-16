import { browse, type DbConn } from './client';
import { dialectOf, type Dialect } from './dialect';
import type { SchemaProvider, TableInfo } from './completion-core';

const MAX_SCHEMAS = 10;
const COLUMN_WAIT_MS = 2000;

const keyOf = (t: TableInfo) => `${t.schema ?? ''}\u0000${t.name}`;

/** Daftar tabel dan kolom untuk autocomplete. Tabel dimuat sekali per database; kolom malas (hanya tabel yang dirujuk query). */
export class SchemaCache implements SchemaProvider {
  readonly dialect: Dialect;
  private list: TableInfo[] = [];
  private cols = new Map<string, string[]>();
  private pending = new Map<string, Promise<void>>();
  private defSchema: string | undefined;
  private loading: Promise<void> | null = null;
  private database: string;

  constructor(private conn: DbConn, database: string) {
    this.dialect = dialectOf(conn.kind);
    this.database = database;
  }

  tables = () => this.list;
  defaultSchema = () => this.defSchema;
  columns = (t: TableInfo) => this.cols.get(keyOf(t));

  /** Ganti database/schema aktif: cache dibuang dan dimuat ulang. */
  setDatabase(db: string): void {
    if (db === this.database) return;
    this.database = db;
    this.list = [];
    this.cols.clear();
    this.pending.clear();
    this.defSchema = undefined;
    this.loading = null;
    void this.load();
  }

  load(): Promise<void> {
    this.loading ??= this.doLoad().catch(() => {
      // Autocomplete bersifat bantuan: galat browse tidak boleh mengganggu editor.
    });
    return this.loading;
  }

  private effectiveDb(): string {
    return this.database || this.conn.database || '';
  }

  private async doLoad(): Promise<void> {
    const d = this.dialect;
    const db = this.effectiveDb();
    if (d === 'mysql') {
      if (!db) return;
      const r = await browse(this.conn.id, { op: 'tables', database: db });
      this.list = r.items.map((t) => ({ name: t.name, view: t.kind === 'view' }));
    } else if (d === 'sqlite') {
      const r = await browse(this.conn.id, { op: 'tables', database: 'main' });
      this.list = r.items.map((t) => ({ name: t.name, view: t.kind === 'view' }));
    } else if (d === 'oracle') {
      // Schema terpilih; kosong = schema sesi (tabel tampil tanpa kualifikasi).
      const r = await browse(this.conn.id, { op: 'tables', schema: this.database || undefined });
      this.list = r.items.map((t) => ({ name: t.name, view: t.kind === 'view' }));
    } else {
      // postgres / sqlserver: tabel per schema non-sistem.
      const base = d === 'sqlserver' ? db || 'master' : this.database || undefined;
      const sr = await browse(this.conn.id, { op: 'schemas', database: base });
      const schemas = sr.items.filter((s) => !s.meta?.system).map((s) => s.name);
      const def = d === 'sqlserver' ? 'dbo' : 'public';
      schemas.sort((a, b) => (a === def ? -1 : b === def ? 1 : 0));
      this.defSchema = schemas.includes(def) ? def : schemas[0];
      const parts = await Promise.all(
        schemas.slice(0, MAX_SCHEMAS).map((schema) =>
          browse(this.conn.id, { op: 'tables', database: base, schema })
            .then((r) => r.items.map((t): TableInfo => ({ schema, name: t.name, view: t.kind === 'view' })))
            .catch(() => [] as TableInfo[]),
        ),
      );
      this.list = parts.flat();
    }
  }

  private fetchColumns(t: TableInfo): Promise<void> {
    const k = keyOf(t);
    let p = this.pending.get(k);
    if (!p) {
      const d = this.dialect;
      const base = d === 'sqlserver' ? this.effectiveDb() || 'master' : d === 'sqlite' ? 'main' : d === 'mysql' ? this.effectiveDb() : this.database || undefined;
      p = browse(this.conn.id, { op: 'columns', database: base, schema: t.schema ?? (d === 'oracle' ? this.database || undefined : undefined), table: t.name })
        .then((r) => void this.cols.set(k, r.items.map((c) => c.name)))
        .catch(() => void this.cols.set(k, [])); // jangan ulangi tabel yang gagal
      this.pending.set(k, p);
    }
    return p;
  }

  async ensureColumns(ts: TableInfo[]): Promise<void> {
    await this.load();
    const todo = ts.filter((t) => !this.cols.has(keyOf(t)));
    if (!todo.length) return;
    const all = Promise.all(todo.map((t) => this.fetchColumns(t)));
    await Promise.race([all, new Promise<void>((r) => setTimeout(r, COLUMN_WAIT_MS))]);
  }
}
