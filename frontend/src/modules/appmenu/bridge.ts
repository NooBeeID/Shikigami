import type { AppConfig } from './types';
import { remoteActive, pickRemoteDirectory } from '../remote/host';
import { isWeb } from '../../lib/ipc';

// Di browser konfigurasi app (zoom dll.) per perangkat, jadi disimpan di localStorage.
const WEB_CFG_KEY = 'shikigami.appconfig';
function webCfg(): AppConfig {
  try {
    return { zoom: 100, ...(JSON.parse(localStorage.getItem(WEB_CFG_KEY) ?? '{}') as Partial<AppConfig>) };
  } catch {
    return { zoom: 100 };
  }
}

function bridge(): any {
  return (window as any).go?.main?.Bridge;
}

export async function getAppConfig(): Promise<AppConfig> {
  if (isWeb) return webCfg();
  try {
    const fn = bridge()?.AppConfigGet;
    if (typeof fn !== 'function') return { zoom: 100 };
    return (await fn.call(bridge())) as AppConfig;
  } catch {
    return { zoom: 100 };
  }
}

export async function setAppConfig(patch: Partial<AppConfig>): Promise<AppConfig> {
  if (isWeb) {
    const next = { ...webCfg(), ...patch };
    try { localStorage.setItem(WEB_CFG_KEY, JSON.stringify(next)); } catch { /* abaikan */ }
    return next;
  }
  try {
    const fn = bridge()?.AppConfigSet;
    if (typeof fn !== 'function') return { zoom: 100, ...patch };
    return (await fn.call(bridge(), patch)) as AppConfig;
  } catch {
    return { zoom: 100, ...patch };
  }
}

export async function pickDirectory(): Promise<string | null> {
  // Bekerja di server remote: dialog native hanya melihat disk lokal, jadi pakai pemilih server.
  // Di browser tidak ada dialog native: selalu pakai pemilih folder milik daemon.
  if (isWeb || remoteActive()) return pickRemoteDirectory();
  try {
    const fn = bridge()?.OpenDirectoryDialog;
    if (typeof fn !== 'function') return null;
    const r = await fn.call(bridge());
    return typeof r === 'string' && r !== '' ? r : null;
  } catch {
    return null;
  }
}
