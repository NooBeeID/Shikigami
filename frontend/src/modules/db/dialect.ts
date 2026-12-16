/** Dialek SQL tanpa dependensi (dipakai juga oleh modul yang diuji di Node). */
export type Dialect = 'postgres' | 'mysql' | 'sqlserver' | 'oracle' | 'sqlite';

/** Anggota keluarga mengikuti induknya: MariaDB/TiDB = MySQL, CockroachDB = PostgreSQL. */
export function dialectOf(kind: string): Dialect {
  switch (kind) {
    case 'mysql':
    case 'mariadb':
    case 'tidb':
      return 'mysql';
    case 'postgres':
    case 'cockroachdb':
      return 'postgres';
    case 'sqlserver':
    case 'oracle':
    case 'sqlite':
      return kind;
  }
  return 'postgres';
}

export function quoteIdentFor(d: Dialect): (s: string) => string {
  if (d === 'mysql') return (s) => '`' + s.replace(/`/g, '``') + '`';
  if (d === 'sqlserver') return (s) => '[' + s.replace(/]/g, ']]') + ']';
  return (s) => '"' + s.replace(/"/g, '""') + '"';
}

/** Identifier perlu dikutip? (huruf besar di PostgreSQL, huruf kecil di Oracle, spasi, dsb.) */
export function needsQuote(d: Dialect, name: string): boolean {
  switch (d) {
    case 'postgres':
      return !/^[a-z_][a-z0-9_$]*$/.test(name);
    case 'oracle':
      return !/^[A-Z_][A-Z0-9_$#]*$/.test(name);
    case 'sqlserver':
      return !/^[A-Za-z_@#][\w$@#]*$/.test(name);
  }
  return !/^[A-Za-z_][\w$]*$/.test(name);
}
