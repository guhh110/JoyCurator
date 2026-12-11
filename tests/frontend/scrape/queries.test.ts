import { createRenderer, h, nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useScrape } from '../../../frontend/src/features/scrape/useScrape'

vi.mock('../../../frontend/src/app/runtime', () => ({ useRuntime: () => ({ executing: ref(true), refreshRecords: vi.fn(async () => {}) }) }))
const renderer = createRenderer<object, object>({
  createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
  insert: () => {}, remove: () => {}, setText: () => {}, setElementText: () => {}, patchProp: () => {},
  parentNode: () => null, nextSibling: () => null,
})
const cleanup: (() => void)[] = []
afterEach(() => { cleanup.splice(0).forEach(fn => fn()); vi.unstubAllGlobals() })
async function settle() { for (let i = 0; i < 30; i++) await Promise.resolve(); await nextTick() }
function fixture() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  let state!: ReturnType<typeof useScrape>
  const app = renderer.createApp({ setup() { state = useScrape(); return () => h('div') } })
  app.use(VueQueryPlugin, { queryClient: client }); app.mount({})
  const close = () => { app.unmount(); client.clear() }
  cleanup.push(close)
  return { state, client, close }
}

describe('scrape query ownership', () => {
  it('keeps every cursor page in the query cache and resets pages when search changes', async () => {
    let count = 1
    vi.stubGlobal('fetch', vi.fn(async (path: string) => {
      const url = new URL(path, 'http://localhost')
      const search = url.searchParams.get('q')
      const second = !!url.searchParams.get('cursor')
      const id = search ? 3 : second ? 2 : 1
      return new Response(JSON.stringify({ items: [{ type: 'movie', tmdbId: id, total: count }], nextCursor: second || search ? '' : 'next' }))
    }))
    const { state, client } = fixture()
    await settle()
    expect(state.works.value.map(work => work.tmdbId)).toEqual([1])
    await state.loadMore()
    expect(state.works.value.map(work => work.tmdbId)).toEqual([1, 2])
    count = 4
    await client.invalidateQueries({ queryKey: ['scrape', 'works'] })
    expect(state.works.value.map(work => work.total)).toEqual([4, 4])
    state.query.value = 'other'
    await settle()
    expect(state.works.value.map(work => work.tmdbId)).toEqual([3])
    expect(state.cursor.value).toBe('')
  })
  it('aborts an unfinished page query when the page is disposed', async () => {
    let signal: AbortSignal | undefined
    vi.stubGlobal('fetch', vi.fn((_path: string, options: RequestInit) => new Promise<Response>((_resolve, reject) => {
      signal = options.signal as AbortSignal
      signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    })))
    const { close } = fixture()
    await settle()
    expect(signal?.aborted).toBe(false)
    close()
    cleanup.length = 0
    expect(signal?.aborted).toBe(true)
  })
})

it('discovers newly registered videos without selecting them or replacing the current selection', async () => {
  let items = [{ path: '/target/one.mkv', type: 'movie', tmdbId: 1, state: 'pending', season: -1, episodes: [] }]
  vi.stubGlobal('fetch', vi.fn(async (path: string) => new Response(JSON.stringify(path === '/api/scrape/works/movie/1' ? items : { items: [{ type: 'movie', tmdbId: 1, total: items.length }], nextCursor: '' }))))
  const { state, client } = fixture()
  await settle()
  state.openWork(state.works.value[0]!)
  await settle()
  state.toggle(state.current.value[0]!)
  expect(state.selected.value).toEqual(['/target/one.mkv'])
  items = [...items, { ...items[0]!, path: '/target/two.mkv' }]
  await client.invalidateQueries({ queryKey: ['scrape'] })
  await settle()
  expect(state.current.value).toHaveLength(2)
  expect(state.selected.value).toEqual(['/target/one.mkv'])
  items = items.map(item => item.path.endsWith('one.mkv') ? { ...item, state: 'queued' } : item)
  await client.invalidateQueries({ queryKey: ['scrape'] })
  await settle()
  expect(state.selected.value).toEqual([])
  state.toggle(state.current.value[0]!)
  expect(state.selected.value).toEqual([])
})


it('submits scrape options, drops stale previews, and does not execute an empty plan', async () => {
  const work = { type: 'movie', tmdbId: 1, total: 1 }
  const item = { path: '/target/one.mkv', type: 'movie', tmdbId: 1, state: 'pending' }
  const fetch = vi.fn(async (path: string, init?: RequestInit) => {
    if (path === '/api/scrape/preview') {
      const request = JSON.parse(init!.body as string)
      return new Response(JSON.stringify({ ...request, id: 'plan', title: 'Film', artifacts: [], skipped: ['/target/one.nfo'], issues: [] }))
    }
    return new Response(JSON.stringify(path.endsWith('/movie/1') ? [item] : { items: [work], nextCursor: '' }))
  })
  vi.stubGlobal('fetch', fetch)
  const { state } = fixture(); await settle()
  state.openWork(state.works.value[0]!); await settle(); state.toggle(state.current.value[0]!)
  state.content.value = 'nfo'; state.onlyMissing.value = true
  await state.prepare()
  const call = fetch.mock.calls.find(call => call[0] === '/api/scrape/preview')!
  expect(JSON.parse(call[1]!.body as string)).toEqual({ paths: ['/target/one.mkv'], content: 'nfo', onlyMissing: true })
  expect(state.preview.value?.skipped).toEqual(['/target/one.nfo'])
  await state.execute()
  expect(fetch.mock.calls.some(call => call[0] === '/api/scrape/execute')).toBe(false)
  state.content.value = 'images'
  expect(state.preview.value).toBeNull()
  expect(state.selected.value).toEqual(['/target/one.mkv'])
})

it('ignores an old preview response after scrape options change', async () => {
  let resolve!: (value: Response) => void
  let signal!: AbortSignal
  vi.stubGlobal('fetch', vi.fn(async (path: string, init?: RequestInit) => {
    if (path === '/api/scrape/preview') {
      signal = init!.signal as AbortSignal
      return new Promise<Response>(done => { resolve = done })
    }
    return new Response(JSON.stringify(path.endsWith('/movie/1') ? [] : { items: [], nextCursor: '' }))
  }))
  const { state } = fixture(); await settle()
  state.openWork({ type: 'movie', tmdbId: 1 } as any)
  await settle(); state.selected.value = ['/target/one.mkv']
  const pending = state.prepare(); await settle()
  state.onlyMissing.value = false
  expect(signal.aborted).toBe(true)
  resolve(new Response(JSON.stringify({ id: 'old', artifacts: ['old.nfo'], skipped: [], issues: [] })))
  await pending
  expect(state.preview.value).toBeNull()
})

it('submits selected show and season posters from the registered-work preview', async () => {
  const fetch = vi.fn(async (path: string) => {
    if (path === '/api/scrape/execute') return new Response(JSON.stringify({ id: 'run' }))
    if (path === '/api/scrape/preview') return new Response(JSON.stringify({ id: 'plan', artifacts: ['/show/poster.jpg'], issues: [], posters: [
      { id: 'show', selected: '/zh.jpg', skipped: false }, { id: 'season', selected: '/season.jpg', skipped: false }, { id: 'existing', selected: '/existing.jpg', skipped: true },
    ] }))
    return new Response(JSON.stringify(path.endsWith('/tv/2') ? [{ path: '/show/one.mkv', type: 'tv', tmdbId: 2, state: 'pending' }] : { items: [{ type: 'tv', tmdbId: 2, total: 1 }], nextCursor: '' }))
  })
  vi.stubGlobal('fetch', fetch)
  const { state } = fixture(); await settle()
  state.openWork(state.works.value[0]!); await settle(); state.toggle(state.current.value[0]!)
  await state.prepare()
  state.preview.value!.posters[0]!.selected = '/fr.png'
  await state.execute()
  expect(JSON.parse(fetch.mock.calls.find(call => call[0] === '/api/scrape/execute')![1].body)).toEqual({ id: 'plan', posters: [{ id: 'show', path: '/fr.png' }, { id: 'season', path: '/season.jpg' }] })
})
