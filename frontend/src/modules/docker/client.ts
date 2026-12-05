import { call } from '../../lib/ipc';

export interface Container {
  id: string;
  name: string;
  image: string;
  command: string;
  state: string; // running, exited, paused, restarting, created, dead
  status: string;
  ports: string[];
  createdAt: number; // unix detik; 0 bila tak diketahui
  created: string;
  runningFor: string;
}

export interface PortMapping { container: string; hostIp?: string; hostPort?: string }
export interface Mount { type: string; name?: string; source: string; destination: string; mode?: string; rw: boolean }
export interface NetworkInfo { name: string; ip?: string; gateway?: string; mac?: string; aliases?: string[] }

export interface Detail {
  id: string; name: string; image: string; imageId: string; command: string; created: string;
  state: string; running: boolean; paused: boolean; restarting: boolean;
  startedAt: string; finishedAt: string; exitCode: number; oomKilled: boolean; stateError?: string; health?: string;
  ports: PortMapping[]; env: string[]; mounts: Mount[]; networks: NetworkInfo[]; labels: Record<string, string>;
  restartPolicy: string; restartCount: number; memoryLimit: number; nanoCpus: number; platform?: string;
}

export interface Stats { cpu: string; memUsage: string; memPerc: string; netIo: string; blockIo: string; pids: string }

export interface DockerError { code: string; message: string }

export type Action = 'start' | 'stop' | 'restart';
export type StateFilter = 'all' | 'running' | 'stopped';

/** Galat daemon berformat "[kode] pesan"; bentuk lain jadi kode 'unknown'. */
export function parseDockerError(x: unknown): DockerError {
  if (x && typeof x === 'object' && 'code' in x && 'message' in x && !(x instanceof Error)) {
    const o = x as { code: unknown; message: unknown };
    if (typeof o.code === 'string' && typeof o.message === 'string') return { code: o.code, message: o.message };
  }
  const msg = x instanceof Error ? x.message : String(x);
  const m = /^\[([a-z_]+)\]\s*(.*?)(?:\s*\(kode -?\d+\))?$/s.exec(msg);
  if (m) return { code: m[1], message: m[2] || msg };
  return { code: 'unknown', message: msg };
}

/** Judul ringkas untuk kode galat; pesan lengkap tetap dari daemon. */
export function errorTitle(e: DockerError): string {
  switch (e.code) {
    case 'cli_missing': return 'Docker belum terpasang';
    case 'daemon_down': return 'Daemon Docker tidak berjalan';
    case 'permission': return 'Izin ke Docker ditolak';
    case 'not_found': return 'Container tidak ditemukan';
    case 'timeout': return 'Waktu habis';
    default: return 'Terjadi galat';
  }
}

/** Galat yang membuat daftar lama tidak lagi bermakna (Docker tak terjangkau). */
export function isUnreachable(e: DockerError | null): boolean {
  return !!e && (e.code === 'cli_missing' || e.code === 'daemon_down' || e.code === 'permission');
}

async function wrap<T>(p: Promise<T>): Promise<T> {
  try { return await p; } catch (e) { throw parseDockerError(e); }
}

export async function listContainers(): Promise<Container[]> {
  const r = await wrap(call<{ containers: Container[] | null }>('docker.list'));
  return Array.isArray(r?.containers) ? r.containers.map((c) => ({ ...c, ports: c.ports ?? [] })) : [];
}
export const inspectContainer = (id: string) => wrap(call<Detail>('docker.inspect', { id }));
export const containerStats = (id: string) => wrap(call<Stats>('docker.stats', { id }));
export const runAction = (action: Action, id: string) => wrap(call(`docker.${action}`, { id }));
export async function snapshotLogs(id: string, tail: number): Promise<string[]> {
  const r = await wrap(call<{ lines: string[] | null }>('docker.logs', { id, tail }));
  return r?.lines ?? [];
}
export const followLogs = (streamId: string, id: string, tail: number) =>
  wrap(call('docker.logs.follow', { streamId, id, tail }));
export const keepaliveLogs = (streamId: string) => call('docker.logs.keepalive', { streamId });
export const stopLogs = (streamId: string) => call('docker.logs.stop', { streamId });

export const isRunningState = (s: string): boolean => s === 'running' || s === 'restarting' || s === 'paused';

export function matchesFilter(c: Container, f: StateFilter, q: string): boolean {
  if (f === 'running' && c.state !== 'running') return false;
  if (f === 'stopped' && isRunningState(c.state)) return false;
  const needle = q.trim().toLowerCase();
  if (!needle) return true;
  return c.name.toLowerCase().includes(needle) || c.image.toLowerCase().includes(needle) || c.id.toLowerCase().startsWith(needle);
}

export function stateTone(s: string): 'ok' | 'warn' | 'off' | 'bad' {
  switch (s) {
    case 'running': return 'ok';
    case 'paused': case 'restarting': case 'created': return 'warn';
    case 'dead': return 'bad';
    default: return 'off';
  }
}

export function relativeAge(c: { createdAt: number; created?: string }, now = Date.now()): string {
  if (!c.createdAt) return c.created ?? '';
  return relativeFrom(c.createdAt * 1000, now);
}

export function relativeFrom(ms: number, now = Date.now()): string {
  const d = Math.max(0, (now - ms) / 1000);
  if (d < 60) return 'baru saja';
  const m = Math.floor(d / 60);
  if (m < 60) return `${m} menit lalu`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} jam lalu`;
  const days = Math.floor(h / 24);
  if (days < 30) return `${days} hari lalu`;
  const mo = Math.floor(days / 30);
  if (mo < 12) return `${mo} bulan lalu`;
  return `${Math.floor(days / 365) || 1} tahun lalu`;
}

export function formatBytes(n: number): string {
  if (!(n > 0)) return '-';
  const u = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
  return `${v >= 10 || i === 0 ? Math.round(v) : v.toFixed(1)} ${u[i]}`;
}

export function formatTime(iso: string): string {
  if (!iso) return '-';
  const t = Date.parse(iso);
  return Number.isNaN(t) ? iso : new Date(t).toLocaleString();
}

/** Pemetaan port host ringkas, mis. "8080->80/tcp". */
export function portLabel(p: string): string {
  return p.replace(/^(?:0\.0\.0\.0|\[::\]):/, '');
}

const ANSI = /\x1b\[[0-9;?]*[ -/]*[@-~]/g;
const TS = /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})) ?/;

export interface LogLine { ts: string; text: string }

/** Pisahkan timestamp RFC3339 di awal baris dan buang escape ANSI. */
export function parseLogLine(raw: string): LogLine {
  const m = TS.exec(raw);
  const ts = m ? m[1] : '';
  const text = (m ? raw.slice(m[0].length) : raw).replace(ANSI, '');
  return { ts, text };
}

export function randomStreamId(): string {
  const a = new Uint8Array(8);
  crypto.getRandomValues(a);
  return Array.from(a, (b) => b.toString(16).padStart(2, '0')).join('');
}

const SECRET_KEY = /pass(word|wd)?|secret|token|api[_-]?key|private|credential|auth/i;
export function isSecretEnv(entry: string): boolean {
  const k = entry.split('=', 1)[0];
  return SECRET_KEY.test(k);
}
