import type { Rollup } from 'vite'

type Chunk = Pick<Rollup.OutputChunk, 'type' | 'fileName' | 'isEntry' | 'imports'> & {
  modules: Record<string, unknown>
}
type Bundle = Record<string, Chunk | { type: 'asset' }>

const privateChunk = /(?:^|\/)privateNotes-[^/]+\.js$/
const evmChunk = /(?:^|\/)vendor-evm-[^/]+\.js$/
const postQuantum = /(?:^|\/)@noble\/post-quantum(?:\/|$)/
const oxPostQuantum = /(?:^|\/)node_modules\/ox\/node_modules\/@noble\/post-quantum(?:\/|$)/
const privateSource = /(?:^|\/)src\/lib\/notes\/(?:privateNotes(?:\.[cm]?[jt]sx?)?$|crypto\/)/

/** Check actual module ownership before Rollup discards it. The CLI separately checks HTML and Workbox. */
export function assertNotesBundleGraph(bundle: Bundle, env: Record<string, unknown>) {
  const enabled = env.VITE_ENABLE_NOTES_ENCRYPTED === 'true'
  const evmEnabled = env.VITE_ENABLE_EVM === 'true'
  const entries = new Set<string>()
  let hasPostQuantum = false
  for (const chunk of Object.values(bundle)) {
    if (chunk.type !== 'chunk') continue
    if (chunk.isEntry) entries.add(chunk.fileName)
    for (const id of Object.keys(chunk.modules)) {
      const path = id.replaceAll('\\', '/').split('?')[0]
      // viem -> ox@0.16+ nests its own @noble/post-quantum copy inside the lazy
      // vendor-evm chunk when EVM is enabled; it is not Memba Private Notes.
      if (evmEnabled && evmChunk.test(chunk.fileName) && oxPostQuantum.test(path)) continue
      const vendor = postQuantum.test(path)
      if (!vendor && !privateSource.test(path)) continue
      if (!enabled) {
        throw new Error(`VITE_ENABLE_NOTES_ENCRYPTED is off but ${chunk.fileName} contains ${id}`)
      }
      if (!privateChunk.test(chunk.fileName)) {
        throw new Error(`${chunk.fileName} contains ${id} outside the lazy privateNotes-* chunk`)
      }
      if (vendor) hasPostQuantum = true
    }
  }

  // Follow static imports only. A non-entry chunk can still load eagerly through a shared dependency.
  for (const file of entries) {
    if (privateChunk.test(file)) throw new Error(`${file} is in the eager entry graph. Private Notes must load lazily.`)
    const chunk = bundle[file]
    if (chunk?.type === 'chunk') for (const dependency of chunk.imports) entries.add(dependency)
  }
  if (enabled && env.VITE_MEMBA_OS === 'true' && env.VITE_ENABLE_NOTES === 'true' && !hasPostQuantum) {
    throw new Error('Private Notes is enabled but the bundle contains no @noble/post-quantum modules')
  }
}
