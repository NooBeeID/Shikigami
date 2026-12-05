import assert from 'node:assert/strict';
import test from 'node:test';
import { findCandidates, toRootRelative } from './links-detect.ts';

const f = (t) => findCandidates(t).map((c) => [c.kind, c.target, c.line]);

test('url https dan trailing punctuation', () => {
  assert.deepEqual(f('buka https://example.com/a?b=1, lalu'), [['url', 'https://example.com/a?b=1', undefined]]);
  assert.deepEqual(f('(lihat https://x.dev/y).'), [['url', 'https://x.dev/y', undefined]]);
  assert.deepEqual(f('https://en.wikipedia.org/wiki/Foo_(bar)'), [['url', 'https://en.wikipedia.org/wiki/Foo_(bar)', undefined]]);
});

test('path relatif, absolut, dan baris:kolom', () => {
  assert.deepEqual(f('edit src/modules/terminal/TerminalTab.svelte:22:5 ya'), [['path', 'src/modules/terminal/TerminalTab.svelte', 22]]);
  assert.deepEqual(f('./a/b.ts dan ../c/d.go'), [['path', './a/b.ts', undefined], ['path', '../c/d.go', undefined]]);
  assert.deepEqual(f('/Users/x/proj/main.go'), [['path', '/Users/x/proj/main.go', undefined]]);
  assert.deepEqual(f('buka README.md'), [['path', 'README.md', undefined]]);
});

test('bukan path: versi, url tidak ganda', () => {
  assert.deepEqual(f('versi 1.2.3 selesai'), []);
  assert.deepEqual(f('https://a.com/b/c.html'), [['url', 'https://a.com/b/c.html', undefined]]);
});

test('toRootRelative', () => {
  assert.equal(toRootRelative('src/a.ts', '/p', '/p'), 'src/a.ts');
  assert.equal(toRootRelative('/p/src/a.ts', '/p/sub', '/p'), 'src/a.ts');
  assert.equal(toRootRelative('../a.ts', '/p/sub', '/p'), 'a.ts');
  assert.equal(toRootRelative('/etc/hosts', '/p', '/p'), null);
  assert.equal(toRootRelative('../../x', '/p', '/p'), null);
  assert.equal(toRootRelative('~/x', '/p', '/p'), null);
});
