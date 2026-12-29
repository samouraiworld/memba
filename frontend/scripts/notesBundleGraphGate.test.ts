import { describe, expect, it } from 'vitest'
import { assertNotesBundleGraph } from './notesBundleGraphGate'

const on = { VITE_MEMBA_OS: 'true', VITE_ENABLE_NOTES: 'true', VITE_ENABLE_NOTES_ENCRYPTED: 'true' }
const ids = [
  '/repo/node_modules/@noble/post-quantum/ml-kem.js',
  '/repo/src/lib/notes/privateNotes.ts',
  '/repo/src/lib/notes/crypto/identity.ts',
  'C:\\repo\\src\\lib\\notes\\crypto\\wrap.ts?commonjs-proxy',
]
const lazy = 'assets/privateNotes-abc.js'
const entry = 'assets/index-xyz.js'

function chunk(fileName: string, modules: string[], isEntry = false, imports: string[] = []) {
  return { type: 'chunk' as const, fileName, isEntry, imports, modules: Object.fromEntries(modules.map(id => [id, {}])) }
}
const isolated = { [entry]: chunk(entry, [], true), [lazy]: chunk(lazy, ids) }

describe('Private Notes Rollup graph', () => {
  it('allows public Notes and unrelated noble packages with the flag off', () => {
    expect(() => assertNotesBundleGraph({
      [entry]: chunk(entry, ['/src/lib/notes/config.ts', '/node_modules/@noble/hashes/sha2.js'], true),
      'index.html': { type: 'asset' },
    }, {})).not.toThrow()
  })

  it.each(ids)('rejects %s anywhere with the flag off', id => {
    expect(() => assertNotesBundleGraph({ [lazy]: chunk(lazy, [id]) }, { VITE_ENABLE_NOTES_ENCRYPTED: 'false' }))
      .toThrow(/VITE_ENABLE_NOTES_ENCRYPTED is off/)
  })

  it('allows an isolated lazy chunk without inspecting its text', () => {
    expect(() => assertNotesBundleGraph(isolated, on)).not.toThrow()
  })

  it.each(ids)('rejects %s duplicated into a different lazy chunk', id => {
    const other = 'assets/other.js'
    expect(() => assertNotesBundleGraph({ ...isolated, [other]: chunk(other, [id]) }, on)).toThrow(/other.js.*outside/)
  })

  it('rejects an entry chunk even with the expected name', () => {
    expect(() => assertNotesBundleGraph({ [lazy]: chunk(lazy, ids, true) }, on)).toThrow(/eager entry/)
  })

  it('follows transitive static imports from the entry through cycles', () => {
    const shared = 'assets/shared.js'
    expect(() => assertNotesBundleGraph({
      ...isolated, [entry]: chunk(entry, [], true, [shared]), [shared]: chunk(shared, [], false, [entry, lazy]),
    }, on)).toThrow(/eager entry/)
  })

  it('requires the dependency only for builds that include encrypted OS Notes', () => {
    const missing = { [lazy]: chunk(lazy, ids.slice(1)) }
    expect(() => assertNotesBundleGraph(missing, on)).toThrow(/no @noble\/post-quantum/)
    expect(() => assertNotesBundleGraph({}, { ...on, VITE_ENABLE_NOTES: 'false' })).not.toThrow()
    expect(() => assertNotesBundleGraph({}, { ...on, VITE_MEMBA_OS: 'false' })).not.toThrow()
  })

  it('allows ox nested @noble/post-quantum only inside vendor-evm when EVM is enabled', () => {
    const oxPq = '/repo/node_modules/ox/node_modules/@noble/post-quantum/ml-dsa.js'
    const evm = 'assets/vendor-evm-def.js'
    expect(() => assertNotesBundleGraph({ [evm]: chunk(evm, [oxPq]) }, { VITE_ENABLE_EVM: 'true' })).not.toThrow()
    expect(() => assertNotesBundleGraph({ [evm]: chunk(evm, [oxPq]) }, { VITE_ENABLE_EVM: 'false' }))
      .toThrow(/VITE_ENABLE_NOTES_ENCRYPTED is off/)
    expect(() => assertNotesBundleGraph({ [entry]: chunk(entry, [oxPq], true) }, { VITE_ENABLE_EVM: 'true' }))
      .toThrow(/VITE_ENABLE_NOTES_ENCRYPTED is off/)
    expect(() => assertNotesBundleGraph({ [evm]: chunk(evm, [ids[0]]) }, { VITE_ENABLE_EVM: 'true' }))
      .toThrow(/VITE_ENABLE_NOTES_ENCRYPTED is off/)
  })
})
