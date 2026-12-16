import { snippetCompletion, type Completion, type CompletionContext, type CompletionResult, type CompletionSource } from '@codemirror/autocomplete';
import { keywordCompletionSource, MSSQL, MySQL, PLSQL, PostgreSQL, SQLite, type SQLDialect } from '@codemirror/lang-sql';
import { needsQuote, quoteIdentFor, type Dialect } from './dialect';

/** Inti autocomplete tanpa IPC, supaya bisa diuji di Node. SchemaCache (completion.ts) mengimplementasikan SchemaProvider. */

export interface TableInfo { schema?: string; name: string; view?: boolean }

export interface SchemaProvider {
  tables(): TableInfo[];
  defaultSchema(): string | undefined;
  /** Kolom yang sudah termuat (undefined = belum dimuat). */
  columns(t: TableInfo): string[] | undefined;
  /** Muat kolom tabel yang belum ada di cache (kegagalan ditelan; tidak melempar). */
  ensureColumns(ts: TableInfo[]): Promise<void>;
}

export const sqlDialectOf = (d: Dialect): SQLDialect => ({ postgres: PostgreSQL, mysql: MySQL, sqlserver: MSSQL, oracle: PLSQL, sqlite: SQLite })[d];

const IDENT = '(?:[\\w$#]+|"[^"]+"|`[^`]+`|\\[[^\\]]+\\])';
const REF = new RegExp(`\\b(?:from|join|update|into)\\s+(${IDENT}(?:\\s*\\.\\s*${IDENT})?)(?:\\s+(?:as\\s+)?([A-Za-z_][\\w$#]*))?`, 'gi');
const MORE = new RegExp(`^\\s*,\\s*(${IDENT}(?:\\s*\\.\\s*${IDENT})?)(?:\\s+(?:as\\s+)?([A-Za-z_][\\w$#]*))?`, 'i');
const NOT_ALIAS = new Set(
  'where on using join inner left right full cross natural outer group order limit offset union intersect except having set values select fetch for window returning when then else end and or not as from into'.split(' '),
);

/** Ganti string literal dan komentar dengan spasi (panjang tetap) agar tidak ikut diurai. */
export function stripNoise(sql: string): string {
  return sql.replace(/'(?:[^']|'')*'|--[^\n]*|\/\*[\s\S]*?\*\//g, (m) => ' '.repeat(m.length));
}

export function unquote(s: string): string {
  const t = s.trim();
  if (t.length >= 2) {
    const a = t[0], b = t[t.length - 1];
    if ((a === '"' && b === '"') || (a === '`' && b === '`') || (a === '[' && b === ']')) return t.slice(1, -1);
  }
  return t;
}

function splitQualified(s: string): { schema?: string; name: string } {
  const parts = s.split('.').map(unquote);
  return parts.length > 1 ? { schema: parts[parts.length - 2], name: parts[parts.length - 1] } : { name: parts[0] };
}

export interface Ref { table: TableInfo; alias?: string }

export function lookupTable(provider: SchemaProvider, name: string, schema?: string): TableInfo | undefined {
  const n = name.toLowerCase();
  const all = provider.tables().filter((t) => t.name.toLowerCase() === n);
  if (schema) return all.find((t) => t.schema?.toLowerCase() === schema.toLowerCase());
  const def = provider.defaultSchema()?.toLowerCase();
  return all.find((t) => !t.schema || t.schema.toLowerCase() === def) ?? all[0];
}

/** Tabel yang dirujuk teks (FROM/JOIN/UPDATE/INTO), lengkap dengan alias, yang dikenal provider. */
export function references(sql: string, provider: SchemaProvider): Ref[] {
  const text = stripNoise(sql);
  const out: Ref[] = [];
  const push = (q: string, alias?: string) => {
    const { schema, name } = splitQualified(q);
    const table = lookupTable(provider, name, schema);
    if (table) out.push({ table, alias: alias && !NOT_ALIAS.has(alias.toLowerCase()) ? alias : undefined });
  };
  for (const m of text.matchAll(REF)) {
    push(m[1], m[2]);
    let rest = text.slice((m.index ?? 0) + m[0].length);
    for (let g = MORE.exec(rest); g; g = MORE.exec(rest)) {
      push(g[1], g[2]);
      rest = rest.slice(g[0].length);
    }
  }
  return out;
}

const CLAUSE = /\b(select|from|join|where|and|or|on|set|group\s+by|order\s+by|having|into|update|values)\b/gi;

/** Klausa terakhir sebelum kursor: menentukan apakah tabel atau kolom yang lebih relevan. */
function wantsTables(before: string): boolean {
  let last = '';
  for (const m of stripNoise(before).matchAll(CLAUSE)) last = m[1].toLowerCase();
  return last === 'from' || last === 'join' || last === 'into' || last === 'update';
}

export function snippetList(d: Dialect): Completion[] {
  const limitSel =
    d === 'sqlserver' ? 'SELECT TOP ${2:100} *\nFROM ${1:tabel}'
    : d === 'oracle' ? 'SELECT *\nFROM ${1:tabel}\nWHERE ROWNUM <= ${2:100}'
    : 'SELECT *\nFROM ${1:tabel}\nLIMIT ${2:100}';
  const idCol =
    d === 'postgres' ? 'id BIGSERIAL PRIMARY KEY'
    : d === 'mysql' ? 'id BIGINT AUTO_INCREMENT PRIMARY KEY'
    : d === 'sqlserver' ? 'id BIGINT IDENTITY(1,1) PRIMARY KEY'
    : d === 'oracle' ? 'id NUMBER GENERATED ALWAYS AS IDENTITY PRIMARY KEY'
    : 'id INTEGER PRIMARY KEY AUTOINCREMENT';
  const defs: [string, string, string][] = [
    ['sel', 'SELECT ... WHERE', 'SELECT ${3:*}\nFROM ${1:tabel}\nWHERE ${2:kondisi}'],
    ['sell', 'SELECT dengan batas baris', limitSel],
    ['cnt', 'COUNT(*)', 'SELECT COUNT(*)\nFROM ${1:tabel}'],
    ['ins', 'INSERT', 'INSERT INTO ${1:tabel} (${2:kolom})\nVALUES (${3:nilai})'],
    ['upd', 'UPDATE', 'UPDATE ${1:tabel}\nSET ${2:kolom} = ${3:nilai}\nWHERE ${4:kondisi}'],
    ['del', 'DELETE', 'DELETE FROM ${1:tabel}\nWHERE ${2:kondisi}'],
    ['join', 'INNER JOIN', 'SELECT *\nFROM ${1:tabel_a} a\nJOIN ${2:tabel_b} b ON b.${3:id} = a.${4:id}'],
    ['ljoin', 'LEFT JOIN', 'SELECT *\nFROM ${1:tabel_a} a\nLEFT JOIN ${2:tabel_b} b ON b.${3:id} = a.${4:id}'],
    ['grp', 'GROUP BY + COUNT', 'SELECT ${1:kolom}, COUNT(*)\nFROM ${2:tabel}\nGROUP BY ${1:kolom}\nORDER BY COUNT(*) DESC'],
    ['cte', 'WITH (CTE)', 'WITH ${1:nama} AS (\n  ${2:SELECT 1}\n)\nSELECT *\nFROM ${1:nama}'],
    ['case', 'CASE WHEN', 'CASE\n  WHEN ${1:kondisi} THEN ${2:nilai}\n  ELSE ${3:lainnya}\nEND'],
    ['exists', 'EXISTS', 'EXISTS (SELECT 1 FROM ${1:tabel} WHERE ${2:kondisi})'],
    ['crt', 'CREATE TABLE', `CREATE TABLE \${1:tabel} (\n  ${idCol},\n  \${2:kolom} \${3:VARCHAR(100)}\n)`],
  ];
  return defs.map(([label, detail, tpl]) => snippetCompletion(tpl, { label, detail, type: 'text', boost: -2 }));
}

export function sqlSources(d: Dialect, provider: SchemaProvider): CompletionSource[] {
  const quote = quoteIdentFor(d);
  const ident = (n: string) => (needsQuote(d, n) ? quote(n) : n);
  const validFor = /^[\w$#]*$/;
  const dotRe = new RegExp(`(${IDENT})\\.([\\w$#]*)$`);

  const schemaSource: CompletionSource = async (ctx: CompletionContext): Promise<CompletionResult | null> => {
    const line = ctx.state.doc.lineAt(ctx.pos);
    const before = line.text.slice(0, ctx.pos - line.from);
    const doc = ctx.state.doc.toString();
    const defSchema = provider.defaultSchema()?.toLowerCase();

    const dot = dotRe.exec(before);
    if (dot) {
      const qual = unquote(dot[1]).toLowerCase();
      const from = ctx.pos - dot[2].length;
      const refs = references(doc, provider);
      const hit = refs.find((r) => r.alias?.toLowerCase() === qual)?.table
        ?? refs.find((r) => r.table.name.toLowerCase() === qual)?.table
        ?? lookupTable(provider, qual);
      if (hit) {
        await provider.ensureColumns([hit]);
        const options = (provider.columns(hit) ?? []).map((c): Completion => ({ label: c, apply: ident(c), type: 'property', detail: hit.name }));
        return { from, options, validFor };
      }
      const inSchema = provider.tables().filter((t) => t.schema?.toLowerCase() === qual);
      if (inSchema.length) {
        return { from, options: inSchema.map((t): Completion => ({ label: t.name, apply: ident(t.name), type: t.view ? 'interface' : 'class', detail: t.view ? 'view' : 'tabel' })), validFor };
      }
      return null;
    }

    const word = ctx.matchBefore(/[\w$#]*/);
    if (!word || (word.from === word.to && !ctx.explicit)) return null;
    const tablesFirst = wantsTables(doc.slice(0, ctx.pos));
    const refs = references(doc, provider);
    await provider.ensureColumns(refs.map((r) => r.table));

    const options: Completion[] = [];
    const seenSchemas = new Set<string>();
    for (const t of provider.tables()) {
      const qualified = !!t.schema && t.schema.toLowerCase() !== defSchema;
      options.push({
        label: qualified ? `${t.schema}.${t.name}` : t.name,
        apply: qualified ? `${ident(t.schema!)}.${ident(t.name)}` : ident(t.name),
        type: t.view ? 'interface' : 'class',
        detail: t.view ? 'view' : 'tabel',
        boost: tablesFirst ? 2 : 0,
      });
      if (t.schema) seenSchemas.add(t.schema);
    }
    for (const s of seenSchemas) options.push({ label: s, apply: ident(s), type: 'namespace', detail: 'schema', boost: -1 });
    const seenCols = new Set<string>();
    for (const r of refs) {
      for (const c of provider.columns(r.table) ?? []) {
        const key = `${r.table.name}.${c}`;
        if (seenCols.has(key)) continue;
        seenCols.add(key);
        options.push({ label: c, apply: ident(c), type: 'property', detail: r.table.name, boost: tablesFirst ? 0 : 3 });
      }
    }
    return { from: word.from, options, validFor };
  };

  const snippets = snippetList(d);
  const snippetSource: CompletionSource = (ctx) => {
    const word = ctx.matchBefore(/\w+/);
    if (!word) return null;
    return { from: word.from, options: snippets, validFor: /^\w*$/ };
  };

  return [schemaSource, snippetSource, keywordCompletionSource(sqlDialectOf(d), true)];
}
