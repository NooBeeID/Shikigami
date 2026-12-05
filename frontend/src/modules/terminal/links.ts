import { get } from 'svelte/store';
import type { IBufferLine, ILink, ILinkProvider, Terminal } from '@xterm/xterm';
import { call } from '../../lib/ipc';
import { sessions, workspaces, activeProject } from '../../lib/stores';
import { openFilePane } from '../shell/helpers';
import { findCandidates, toRootRelative, type Candidate } from './links-detect';

// Hasil cek keberadaan file per (root, path relatif); mencegah fs.read berulang saat hover.
const exists = new Map<string, Promise<boolean>>();
const CACHE_MAX = 500;

function fileExists(root: string, rel: string): Promise<boolean> {
  const key = root + '\0' + rel;
  let p = exists.get(key);
  if (!p) {
    if (exists.size >= CACHE_MAX) exists.clear();
    // fs.read pada folder atau file hilang gagal -> bukan link file.
    p = call('fs.read', { root, path: rel, offset: 0, limit: 1 }).then(() => true, () => false);
    exists.set(key, p);
  }
  return p;
}

export function openUrl(url: string): void {
  const rt = (window as unknown as { runtime?: { BrowserOpenURL?: (u: string) => void } }).runtime;
  if (rt?.BrowserOpenURL) rt.BrowserOpenURL(url);
  else window.open(url, '_blank', 'noopener');
}

export interface FileHit { root: string; rel: string; projectId: string; workspaceId: string }

/** Cari file di project-project workspace (project aktif lebih dulu). Null bila tidak ada. */
export async function resolveInWorkspace(workspaceId: string, target: string): Promise<FileHit | null> {
  const ws = get(workspaces).find((w) => w.id === workspaceId);
  if (!ws) return null;
  const active = get(activeProject)?.id;
  const projects = [...ws.projects].sort((a, b) => Number(b.id === active) - Number(a.id === active));
  for (const p of projects) {
    const root = p.path.length > 1 ? p.path.replace(/\/+$/, '') : p.path;
    const rel = toRootRelative(target, root, root);
    if (rel !== null && (await fileExists(root, rel))) return { root, rel, projectId: p.id, workspaceId };
  }
  return null;
}

export function openFileHit(h: FileHit): void {
  openFilePane({ projectId: h.projectId, filePath: h.root + '/' + h.rel, workspaceId: h.workspaceId });
}

interface Ctx { cwd: string; root: string; projectId: string; workspaceId: string }

function contextFor(sessionId: string): Ctx | null {
  const s = get(sessions).find((x) => x.id === sessionId);
  if (!s) return null;
  const project = get(workspaces).flatMap((w) => w.projects).find((p) => p.id === s.projectId);
  const trim = (p: string) => (p.length > 1 ? p.replace(/\/+$/, '') : p);
  return { cwd: trim(s.cwd), root: trim(project?.path ?? s.cwd), projectId: s.projectId, workspaceId: s.workspaceId };
}

interface Block { text: string; lines: { y: number; start: number; len: number }[] }

/** Gabungkan baris yang terbungkus (wrap) supaya URL/path panjang tetap satu link. */
function logicalBlock(term: Terminal, y: number): Block | null {
  const buf = term.buffer.active;
  let first = y;
  while (first > 1 && buf.getLine(first - 1)?.isWrapped) first--;
  let text = '';
  const lines: Block['lines'] = [];
  for (let n = first; ; n++) {
    const line: IBufferLine | undefined = buf.getLine(n - 1);
    if (!line) break;
    const next = buf.getLine(n);
    const wrapsOn = !!next?.isWrapped;
    // Baris yang berlanjut dipakai penuh (tanpa trim) agar offset sel tetap sejajar.
    const t = line.translateToString(!wrapsOn);
    lines.push({ y: n, start: text.length, len: t.length });
    text += t;
    if (!wrapsOn) break;
  }
  return lines.some((l) => l.y === y) ? { text, lines } : null;
}

function posOf(block: Block, index: number): { x: number; y: number } {
  for (const l of block.lines) {
    if (index < l.start + l.len) return { x: index - l.start + 1, y: l.y };
  }
  const last = block.lines[block.lines.length - 1];
  return { x: last.len + 1, y: last.y };
}

export function registerTerminalLinks(term: Terminal, sessionId: string): { dispose(): void } {
  const provider: ILinkProvider = {
    provideLinks(y, callback) {
      const block = logicalBlock(term, y);
      if (!block) return callback(undefined);
      const ctx = contextFor(sessionId);
      const cands = findCandidates(block.text);
      Promise.all(
        cands.map(async (c): Promise<{ c: Candidate; rel?: string } | null> => {
          if (c.kind === 'url') return { c };
          if (!ctx) return null;
          const rel = toRootRelative(c.target, ctx.cwd, ctx.root);
          if (rel === null || !(await fileExists(ctx.root, rel))) return null;
          return { c, rel };
        }),
      ).then((rs) => {
        const links: ILink[] = [];
        for (const r of rs) {
          if (!r) continue;
          const start = posOf(block, r.c.index);
          const end = posOf(block, r.c.index + r.c.text.length - 1);
          // Hanya laporkan link yang menyentuh baris yang sedang di-hover.
          if (y < start.y || y > end.y) continue;
          links.push({
            range: { start, end },
            text: r.c.text,
            decorations: { underline: true, pointerCursor: true },
            activate: () => {
              if (r.c.kind === 'url') return openUrl(r.c.target);
              if (!ctx || !r.rel) return;
              openFilePane({ projectId: ctx.projectId, filePath: ctx.root + '/' + r.rel, workspaceId: ctx.workspaceId });
            },
          });
        }
        callback(links.length ? links : undefined);
      }, () => callback(undefined));
    },
  };
  return term.registerLinkProvider(provider);
}
