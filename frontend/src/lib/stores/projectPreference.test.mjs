import assert from 'node:assert/strict';
import test from 'node:test';
import { resolveProjectId, rememberProjectId } from './projectPreference.ts';

function storage() {
  const values = new Map();
  return {
    getItem: (key) => values.get(key) ?? null,
    setItem: (key, value) => values.set(key, value),
    removeItem: (key) => values.delete(key),
  };
}

const workspace = (id) => ({ id, projects: [{ id: 'one' }, { id: 'two' }] });

test('uses remembered project when it still belongs to the workspace', () => {
  const prefs = storage();
  rememberProjectId('ws-a', 'two', prefs);
  assert.equal(resolveProjectId(workspace('ws-a'), prefs), 'two');
});

test('falls back to first project if remembered project is missing', () => {
  const prefs = storage();
  rememberProjectId('ws-a', 'removed', prefs);
  assert.equal(resolveProjectId(workspace('ws-a'), prefs), 'one');
  assert.equal(resolveProjectId({ id: 'ws-a', projects: [] }, prefs), null);
});

test('remembers project separately for each workspace', () => {
  const prefs = storage();
  rememberProjectId('ws-a', 'two', prefs);
  assert.equal(resolveProjectId(workspace('ws-b'), prefs), 'one');
  rememberProjectId('ws-b', 'one', prefs);
  assert.equal(resolveProjectId(workspace('ws-a'), prefs), 'two');
});
