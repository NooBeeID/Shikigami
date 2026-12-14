import { describe, expect, it } from 'vitest';
import { isPromptBarOpen, normalizePromptText, setPromptBarOpen } from './prompt-bar-state';

describe('prompt bar state', () => {
  it('default tertutup dan bisa dibuka/ditutup per sesi', () => {
    expect(isPromptBarOpen('s1')).toBe(false);
    setPromptBarOpen('s1', true);
    expect(isPromptBarOpen('s1')).toBe(true);
    expect(isPromptBarOpen('s2')).toBe(false);
    setPromptBarOpen('s1', false);
    expect(isPromptBarOpen('s1')).toBe(false);
  });
});

describe('normalizePromptText', () => {
  it('mempertahankan rujukan @Vault literal dan merapikan newline', () => {
    expect(normalizePromptText('coba @Vault/stripe\r\nlalu laporkan\n\n')).toBe('coba @Vault/stripe\nlalu laporkan');
    expect(normalizePromptText('satu baris')).toBe('satu baris');
    expect(normalizePromptText('\n\n')).toBe('');
  });
});
