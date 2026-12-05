// Deteksi URL dan path file di teks terminal. Fungsi murni (tanpa DOM/store) agar mudah dites.

export interface Candidate {
  kind: 'url' | 'path';
  /** Teks persis seperti tampil di layar (dipakai untuk garis bawah link). */
  text: string;
  /** Offset awal di teks masukan. */
  index: number;
  /** URL, atau path tanpa akhiran :baris:kolom. */
  target: string;
  line?: number;
  col?: number;
}

const URL_RE = /https?:\/\/[^\s<>"'`]+/g;
// Path: opsional awalan / ./ ../ , minimal satu segmen berikutnya; atau nama.ext.
const PATH_RE = /(?<![\w@./~:-])((?:\.{0,2}\/)?(?:[\w@+.-]+\/)+[\w@+.-]+|[A-Za-z_][\w@+-]*\.[A-Za-z][A-Za-z0-9]{0,7})(?::(\d+)(?::(\d+))?)?(?![\w/])/g;

const PAIRS: Record<string, string> = { ')': '(', ']': '[', '}': '{' };

/** Buang tanda baca di ujung URL; kurung penutup dibuang hanya bila tak berpasangan. */
function trimUrl(u: string): string {
  let s = u;
  while (s.length) {
    const c = s[s.length - 1];
    if (/[.,;:!?'">]/.test(c)) { s = s.slice(0, -1); continue; }
    const open = PAIRS[c];
    if (open && s.split(c).length > s.split(open).length) { s = s.slice(0, -1); continue; }
    break;
  }
  return s;
}

export function findCandidates(text: string): Candidate[] {
  const out: Candidate[] = [];
  const taken: Array<[number, number]> = [];
  for (const m of text.matchAll(URL_RE)) {
    const t = trimUrl(m[0]);
    if (t.length <= 'https://'.length) continue;
    out.push({ kind: 'url', text: t, index: m.index!, target: t });
    taken.push([m.index!, m.index! + t.length]);
  }
  for (const m of text.matchAll(PATH_RE)) {
    const start = m.index!;
    const end = start + m[0].length;
    if (taken.some(([a, b]) => start < b && end > a)) continue;
    const target = m[1];
    // Buang angka versi seperti 1.2.3 dan kata umum ("e.g", "i.e").
    if (/^\d+(\.\d+)+$/.test(target)) continue;
    out.push({
      kind: 'path',
      text: m[0],
      index: start,
      target,
      line: m[2] ? Number(m[2]) : undefined,
      col: m[3] ? Number(m[3]) : undefined,
    });
  }
  return out.sort((a, b) => a.index - b.index);
}

/**
 * Ubah target path menjadi path relatif terhadap root, atau null bila di luar root.
 * "~" tidak didukung (null). cwd dan root absolut tanpa trailing slash.
 */
export function toRootRelative(target: string, cwd: string, root: string): string | null {
  if (target.startsWith('~')) return null;
  const norm = (p: string) => {
    const parts: string[] = [];
    for (const seg of p.split('/')) {
      if (!seg || seg === '.') continue;
      if (seg === '..') parts.pop();
      else parts.push(seg);
    }
    return '/' + parts.join('/');
  };
  const abs = norm(target.startsWith('/') ? target : cwd + '/' + target);
  const r = norm(root);
  if (abs === r) return null;
  if (!abs.startsWith(r === '/' ? '/' : r + '/')) return null;
  return abs.slice(r === '/' ? 1 : r.length + 1);
}
