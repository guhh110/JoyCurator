import { createRenderer, h, nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, expect, it, vi } from 'vitest'
import { useSettingsForm } from '../../../frontend/src/features/settings/useSettingsForm'
import type { Settings } from '../../../frontend/src/model'
const settings = ref<Settings>({ version: 1, sourceRoot: '/source', targetRoot: '/target', proxyURL: '', language: 'zh-CN', hasToken: false, roots: [], rules: { movieFile: '', movieFolder: '', tvFile: '', tvFolder: '', categories: [] }, subtitleSources: [ { provider: 'assrt', enabled: false, username: '', hasKey: true, hasPassword: false }, { provider: 'opensubtitles', enabled: true, username: 'user', hasKey: true, hasPassword: true }, { provider: 'subdl', enabled: false, username: '', hasKey: false, hasPassword: false } ] })
const invalidateQueries = vi.fn(async () => {})
const queue = ref({ recognizing: false })
vi.mock('../../../frontend/src/app/runtime', () => ({ useRuntime: () => ({ executing: ref(false), queue, settingsQuery: { data: settings, refetch: async () => ({ data: settings.value }) }, client: { invalidateQueries } }) }))
const renderer = createRenderer<object, object>({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert: () => {}, remove: () => {}, setText: () => {}, setElementText: () => {}, patchProp: () => {}, parentNode: () => null, nextSibling: () => null })
const cleanup: (() => void)[] = []
afterEach(() => { cleanup.splice(0).forEach(close => close()); vi.unstubAllGlobals(); queue.value = { recognizing: false } })
async function fixture() {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ name: 'settings', path: '/settings', component: { render: () => null } }] })
  await router.push('/settings?section=subtitles')
  let state!: ReturnType<typeof useSettingsForm>
  const app = renderer.createApp({ setup() { state = useSettingsForm(); return () => h('div') } })
  const client = new QueryClient(); app.use(VueQueryPlugin, { queryClient: client }); app.use(router); app.mount({}); cleanup.push(() => { app.unmount(); client.clear() }); await nextTick()
  return state
}
it('tests unsaved source credentials and proxy without saving configuration', async () => {
  const fetch = vi.fn(async () => new Response('{}')); vi.stubGlobal('fetch', fetch)
  const state = await fixture(); expect(state.settingsSection.value).toBe('subtitles')
  state.settings.value!.proxyURL = 'http://127.0.0.1:7890'
  state.subtitleSources.value[0]!.key = 'new-key'
  await state.testSubtitleSource(state.subtitleSources.value[0]!)
  expect(fetch).toHaveBeenCalledTimes(1)
  expect(fetch.mock.calls[0]![0]).toBe('/api/subtitles/providers/assrt/test')
  expect(JSON.parse(fetch.mock.calls[0]![1].body)).toEqual({ provider: 'assrt', enabled: false, username: '', key: 'new-key', proxyURL: 'http://127.0.0.1:7890' })
})
it('omits untouched secrets and explicitly clears requested credentials', async () => {
  const fetch = vi.fn(async () => new Response('{}')); vi.stubGlobal('fetch', fetch)
  const state = await fixture()
  state.subtitleSources.value[0]!.clearKey = true
  state.subtitleSources.value[1]!.enabled = false
  state.subtitleSources.value[2]!.key = 'subdl-key'
  await state.saveSettings()
  const input = JSON.parse(fetch.mock.calls[0]![1].body)
  expect(input.subtitleSources).toEqual([{ provider: 'assrt', enabled: false, username: '', key: '' }, { provider: 'opensubtitles', enabled: false, username: 'user' }, { provider: 'subdl', enabled: false, username: '', key: 'subdl-key' }])
  expect(state.subtitleSources.value.every(source => source.key === '' && source.password === '')).toBe(true)
  queue.value = { recognizing: true }; expect(state.running.value).toBe(true)
})
