export type EmulationProfile = { userAgent?: string; touch?: boolean; dpr?: number };
export type ConsoleEntry = { level: 'log' | 'warn' | 'error'; text: string; ts: number };
