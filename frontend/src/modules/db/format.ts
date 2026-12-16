import { dialect, type Cell, type QueryResult, type SqlKind } from './client';

/** Pengutip identifier SQL menurut jenis. */
export function QuoteIdent(kind: SqlKind): (s: string) => string {
  const d = dialect(kind);
  if (d === 'mysql') return (s) => '`' + s.replace(/`/g, '``') + '`';
  if (d === 'sqlserver') return (s) => '[' + s.replace(/]/g, ']]') + ']';
  return (s) => '"' + s.replace(/"/g, '""') + '"';
}

export function isNumericType(t: string | undefined): boolean {
  if (!t) return false;
  return /^(u?int\d*|tinyint|smallint|mediumint|bigint|integer|serial|float\d*|double|real|numeric|decimal|money|smallmoney|oid|year|number|binary_(float|double))/i.test(t.replace(/^unsigned\s+/i, ''));
}

/** Teks sel untuk tampilan datar (salin/CSV). NULL -> kosong. */
export function cellText(c: Cell): string {
  if (c === null || c === undefined) return '';
  return typeof c === 'string' ? c : String(c);
}

function csvEscape(s: string): string {
  return /[",\r\n]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s;
}

export function toCSV(r: QueryResult): string {
  const cols = r.columns ?? [];
  const lines = [cols.map((c) => csvEscape(c.name)).join(',')];
  for (const row of r.rows ?? []) lines.push(row.map((c) => csvEscape(cellText(c))).join(','));
  return lines.join('\r\n') + '\r\n';
}

export function toTSV(r: QueryResult): string {
  const cols = r.columns ?? [];
  const t = (s: string) => s.replace(/[\t\r\n]+/g, ' ');
  const lines = [cols.map((c) => t(c.name)).join('\t')];
  for (const row of r.rows ?? []) lines.push(row.map((c) => t(cellText(c))).join('\t'));
  return lines.join('\n');
}

/** Array objek JSON; NULL tetap null. */
export function toJSONText(r: QueryResult): string {
  const cols = r.columns ?? [];
  const objs = (r.rows ?? []).map((row) => {
    const o: Record<string, Cell> = {};
    cols.forEach((c, i) => (o[c.name] = row[i]));
    return o;
  });
  return JSON.stringify(objs, null, 2);
}

export function docsToJSONText(docs: string[]): string {
  const parsed = docs.map((d) => {
    try {
      return JSON.parse(d);
    } catch {
      return d;
    }
  });
  return JSON.stringify(parsed, null, 2);
}

export async function copyText(s: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(s);
    return true;
  } catch {
    return false;
  }
}

/** Unduh teks sebagai berkas (bekerja di mode web; di jendela desktop bergantung webview). */
export function downloadText(name: string, mime: string, s: string): void {
  const url = URL.createObjectURL(new Blob([s], { type: mime }));
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 2000);
}

export function fmtDuration(ms: number): string {
  return ms < 1000 ? `${ms} ms` : `${(ms / 1000).toFixed(2)} dtk`;
}

export function fmtTTL(ms: number | undefined): string {
  if (ms === undefined || ms === null) return '';
  if (ms === -1) return 'tanpa TTL';
  if (ms === -2) return 'tidak ada';
  if (ms < 1000) return `${ms} ms`;
  const s = Math.round(ms / 1000);
  if (s < 60) return `${s} dtk`;
  if (s < 3600) return `${Math.floor(s / 60)} mnt ${s % 60} dtk`;
  if (s < 86400) return `${Math.floor(s / 3600)} jam ${Math.floor((s % 3600) / 60)} mnt`;
  return `${Math.floor(s / 86400)} hari ${Math.floor((s % 86400) / 3600)} jam`;
}

export function fmtBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1048576) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1048576).toFixed(1)} MB`;
}

/** Format balasan Redis ala redis-cli. */
export function formatRedisReply(v: unknown, indent = 0): string {
  const pad = ' '.repeat(indent);
  if (v === null || v === undefined) return '(nil)';
  if (typeof v === 'number') return `(integer) ${v}`;
  if (typeof v === 'boolean') return v ? '(true)' : '(false)';
  if (typeof v === 'string') return JSON.stringify(v);
  if (Array.isArray(v)) {
    if (v.length === 0) return '(empty array)';
    const w = String(v.length).length;
    return v
      .map((e, i) => {
        const label = `${String(i + 1).padStart(w)}) `;
        const body = formatRedisReply(e, indent + label.length);
        return (i === 0 ? '' : pad) + label + body;
      })
      .join('\n');
  }
  return String(v);
}
