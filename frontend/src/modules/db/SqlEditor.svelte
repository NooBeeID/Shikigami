<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { EditorState, Prec } from '@codemirror/state';
  import { EditorView, drawSelection, highlightActiveLine, keymap, lineNumbers, placeholder as phExt } from '@codemirror/view';
  import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
  import { autocompletion, closeBrackets, closeBracketsKeymap, completionKeymap } from '@codemirror/autocomplete';
  import { bracketMatching, syntaxHighlighting } from '@codemirror/language';
  import { classHighlighter } from '@lezer/highlight';
  import { sql } from '@codemirror/lang-sql';
  import { dialectOf } from './dialect';
  import { sqlDialectOf, sqlSources, type SchemaProvider } from './completion-core';

  let {
    value = $bindable(''),
    kind,
    schema,
    placeholder = '',
    onrun,
    onselection,
  }: {
    value?: string;
    kind: string;
    schema?: SchemaProvider;
    placeholder?: string;
    onrun?: () => void;
    onselection?: (hasSelection: boolean) => void;
  } = $props();

  let host: HTMLDivElement | undefined = $state();
  let view: EditorView | undefined;

  /** Teks yang sedang diseleksi (kosong bila tidak ada seleksi). */
  export function selectedText(): string {
    if (!view) return '';
    const r = view.state.selection.main;
    return r.empty ? '' : view.state.sliceDoc(r.from, r.to);
  }
  export function focus(): void {
    view?.focus();
  }

  const theme = EditorView.theme({
    '&': { height: '100%', color: 'var(--fg)', backgroundColor: 'var(--bg)', fontSize: '13px' },
    '&.cm-focused': { outline: 'none' },
    '.cm-scroller': { fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace', lineHeight: '1.45' },
    '.cm-content': { caretColor: 'var(--fg)', padding: '6px 0' },
    '.cm-cursor': { borderLeftColor: 'var(--fg)' },
    '.cm-gutters': { backgroundColor: 'var(--bg)', color: 'var(--fg-muted)', border: 'none' },
    '.cm-activeLine': { backgroundColor: 'color-mix(in srgb, var(--fg) 5%, transparent)' },
    '.cm-activeLineGutter': { backgroundColor: 'transparent', color: 'var(--fg)' },
    '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': { backgroundColor: 'color-mix(in srgb, var(--accent) 35%, transparent)' },
    '.cm-matchingBracket': { backgroundColor: 'color-mix(in srgb, var(--accent) 30%, transparent)', outline: 'none' },
    '.cm-placeholder': { color: 'var(--fg-muted)' },
    '.cm-tooltip': { backgroundColor: 'var(--bg-elev)', color: 'var(--fg)', border: '1px solid var(--border)', borderRadius: '6px' },
    '.cm-tooltip-autocomplete > ul': { fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace', fontSize: '12.5px', maxHeight: '260px' },
    '.cm-tooltip-autocomplete > ul > li[aria-selected]': { backgroundColor: 'var(--accent)', color: '#fff' },
    '.cm-completionDetail': { opacity: '0.65', fontStyle: 'normal', marginLeft: '0.8em' },
    '.cm-completionMatchedText': { textDecoration: 'none', fontWeight: '700' },
  });

  onMount(() => {
    const d = dialectOf(kind);
    const sources = untrack(() => (schema ? sqlSources(d, schema) : []));
    const state = EditorState.create({
      doc: untrack(() => value),
      extensions: [
        Prec.highest(
          keymap.of([
            {
              key: 'Mod-Enter',
              run: () => {
                onrun?.();
                return true;
              },
            },
          ]),
        ),
        lineNumbers(),
        history(),
        drawSelection(),
        highlightActiveLine(),
        bracketMatching(),
        closeBrackets(),
        sql({ dialect: sqlDialectOf(d), upperCaseKeywords: true }),
        syntaxHighlighting(classHighlighter),
        // override: hanya sumber kita (tabel/kolom/snippet/keyword); sumber bawaan bahasa dinonaktifkan.
        autocompletion({ override: sources, icons: true, activateOnTyping: true }),
        keymap.of([...closeBracketsKeymap, ...completionKeymap, ...historyKeymap, indentWithTab, ...defaultKeymap]),
        phExt(placeholder),
        theme,
        EditorView.updateListener.of((u) => {
          if (u.docChanged) {
            const t = u.state.doc.toString();
            if (t !== value) value = t;
          }
          if (u.selectionSet || u.docChanged) onselection?.(!u.state.selection.main.empty);
        }),
      ],
    });
    view = new EditorView({ state, parent: host });
    return () => {
      view?.destroy();
      view = undefined;
    };
  });

  // Perubahan dari luar (riwayat, template) disalin ke editor.
  $effect(() => {
    const v = value;
    if (view && v !== view.state.doc.toString()) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: v } });
    }
  });
</script>

<div class="sqled" bind:this={host} aria-label="Editor query SQL"></div>

<style>
  .sqled { height: 100%; min-height: 0; overflow: hidden; }
  .sqled :global(.cm-editor) { height: 100%; }
  .sqled :global(.tok-keyword) { color: var(--accent); font-weight: 600; }
  .sqled :global(.tok-typeName) { color: #9a6fe0; }
  .sqled :global(.tok-string), .sqled :global(.tok-string2) { color: #3b9c5a; }
  .sqled :global(.tok-number), .sqled :global(.tok-bool), .sqled :global(.tok-null) { color: #d08a2e; }
  .sqled :global(.tok-comment) { color: var(--fg-muted); font-style: italic; }
  .sqled :global(.tok-operator), .sqled :global(.tok-punctuation) { color: var(--fg-muted); }
  .sqled :global(.tok-name), .sqled :global(.tok-variableName) { color: var(--fg); }
</style>
