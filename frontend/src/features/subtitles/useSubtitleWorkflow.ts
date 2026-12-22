import type { Metadata } from './metadata'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { api, name } from '../../api'
import { confirmAction } from '../../app/confirm'
import { notify } from '../../app/toast'
import { useRuntime } from '../../app/runtime'
export interface PoolFile { id: string; name: string; language: string; size: number; container: string }
export interface ResourceProgress { stage: string; file: string; bytes: number; totalBytes: number; speedBps: number; downloadedBytes: number; entries: number; totalEntries: number; contentBytes: number; validated: number; timings: { stage: string; durationMs: number }[] }
export interface PoolResource { id: string; candidate: { metadata: Metadata; resource: string; id: string; provider: string; name: string; language: string; release: string; page: string; downloads: number; rating: number; sourceFileCount: number | null }; state: string; detailState: string; detailError: string; container: string; error: string; files: PoolFile[]; progress: ResourceProgress | null }
export interface KeywordSearch { id: string; keyword: string; providers: string[]; state: string; resources: string[]; results: { provider: string; state: string; count: number; error: string }[]; updated: string }
export interface SubtitlePool { searches: KeywordSearch[]; resources: PoolResource[]; usedBytes: number; limit: number; usage: { file: string; task: string; path: string; submitted: boolean }[] }
export interface FolderVideo { id: string; path: string; files: string[]; existing: string[]; skipped: boolean; submitted: boolean; changed: boolean; available: boolean }
export interface FolderTask { id: string; directory: string; state: string; error: string; updated: string; revision: number; current: string; videos: FolderVideo[]; lastSubmitted: number; preview: { id: string; rows: { source: string; file: string; resource: string; target: string; action: string }[]; issues: string[]; required: number } | null }
export function useSubtitleWorkflow() {
  const runtime = useRuntime(), route = useRoute(), router = useRouter()
  const pool = ref<SubtitlePool>({ searches: [], resources: [], usage: [], usedBytes: 0, limit: 256 * 1024 * 1024 })
  const task = ref<FolderTask | null>(null), folders = ref<FolderTask[]>([]), busy = ref(false), loading = ref(false)
  const keyword = ref(''), providers = ref<string[]>([]), selectedResources = ref<string[]>([]), selectedFiles = ref<string[]>([]), fileSearch = ref(''), language = ref('all')
  const sources = computed(() => runtime.settingsQuery.data.value?.subtitleSources.filter(source => source.enabled) ?? [])
  const current = computed(() => task.value?.videos.find(video => video.id === task.value!.current))
  const dirty = computed(() => !!current.value && JSON.stringify(selectedFiles.value) !== JSON.stringify(current.value.files))
  const activeSearch = computed(() => pool.value.searches.find(search => search.id === route.query.search))
  watch(() => activeSearch.value?.id, () => { if (activeSearch.value) { keyword.value = activeSearch.value.keyword; providers.value = [...activeSearch.value.providers] } })
  const downloaded = computed(() => pool.value.resources.filter(resource => resource.state === 'ready'))
  const draftCount = computed(() => task.value?.videos.filter(video => !video.submitted && video.files.length > 0).length ?? 0)
  const names: Record<string, string> = { assrt: 'Assrt', opensubtitles: 'OpenSubtitles', subdl: 'SubDL' }
  const languages: Record<string, string> = { 'zh-Hans': '简体中文', 'zh-Hant': '繁体中文', 'zh-Hans.en': '简英双语', 'zh-Hant.en': '繁英双语', 'zh.en': '中英双语', zh: '中文', und: '未知语言' }
  const containers: Record<string, string> = { unknown: '待解析', single: '单字幕', zip: 'ZIP', rar: 'RAR', '7z': '7z', multiple: '多文件' }
  const searchSource = ref(''), poolSource = ref(''), poolFilter = ref(''), downloadBatch = ref<string[]>([])
  const searchTabs = computed(() => activeSearch.value?.providers ?? providers.value)
  const poolTabs = computed(() => Object.keys(names).filter(provider => downloaded.value.some(resource => resource.candidate.provider === provider)))
  const searchResources = computed(() => activeSearch.value?.resources.flatMap(id => { const resource = pool.value.resources.find(item => item.id === id); return resource ? [resource] : [] }) ?? [])
  const sourceResults = computed(() => searchResources.value.filter(resource => resource.candidate.provider === searchSource.value))
  const sourceDownloaded = computed(() => downloaded.value.filter(resource => resource.candidate.provider === poolSource.value && (resource.candidate.name+' '+resource.candidate.release+' '+resource.files.map(file=>file.name).join(' ')).toLocaleLowerCase().includes(poolFilter.value.toLocaleLowerCase())))
  const sourceResult = computed(() => activeSearch.value?.results.find(result => result.provider === searchSource.value))
  watch(searchTabs, tabs => { if (!tabs.includes(searchSource.value)) searchSource.value = tabs[0] ?? '' }, { immediate: true })
  watch(poolTabs, tabs => { if (!tabs.includes(poolSource.value)) poolSource.value = tabs[0] ?? '' })
  const batchResources = computed(() => pool.value.resources.filter(resource => downloadBatch.value.includes(resource.id)))
  let timer: ReturnType<typeof setTimeout> | undefined, epoch = 0, disposed = false
  watch(sources, value => { if (!providers.value.length) providers.value = value.map(source => source.provider) }, { immediate: true })
  function receive(value: FolderTask) { if (value.error && value.error !== task.value?.error) notify(value.error, 'error'); task.value = value; selectedFiles.value = [...(value.videos.find(video => video.id === value.current)?.files ?? [])] }
  async function refresh() {
    const version = epoch
    const [poolValue, folderValues] = await Promise.all([api<SubtitlePool>('/subtitles/pool'), api<FolderTask[]>('/subtitles/folders')])
    if (disposed || version !== epoch) return
    for (const resource of poolValue.resources) {
      const previous = pool.value.resources.find(item => item.id === resource.id)
      if (previous?.state === 'downloading' && resource.state !== 'downloading' && resource.error) notify(resource.error, 'error')
      if (previous?.detailState === 'loading' && resource.detailState !== 'loading' && resource.detailError) notify(resource.detailError, 'error')
    }
    pool.value = poolValue; folders.value = folderValues
    if (!downloadBatch.value.length) downloadBatch.value = poolValue.resources.filter(resource => resource.state === 'downloading').map(resource => resource.id)
    if (typeof route.query.folder === 'string') {
      const value = await api<FolderTask>('/subtitles/folders/' + route.query.folder)
      if (disposed || version !== epoch) return
      if (!task.value || value.revision > task.value.revision || value.state !== task.value.state && value.revision === task.value.revision || value.current !== task.value.current && value.revision === task.value.revision) receive(value)
    }
    clearTimeout(timer)
    if (poolValue.searches.some(search => search.state === 'searching') || poolValue.resources.some(resource => resource.state === 'downloading' || resource.detailState==='loading') || task.value?.state === 'scanning') timer = setTimeout(() => void reload(), 1000)
  }
  async function reload() { try { await refresh() } catch (cause) { if (!disposed) notify((cause as Error).message, 'error') } }
  watch(() => [route.query.folder, route.query.search], async () => { epoch++; clearTimeout(timer); task.value = null; loading.value = true; await reload(); loading.value = false }, { immediate: true })
  onBeforeUnmount(() => { disposed = true; epoch++; clearTimeout(timer) })
  async function perform(action: () => Promise<void>) { if (busy.value) return; busy.value = true; try { await action() } catch (cause) { notify((cause as Error).message, 'error') } finally { busy.value = false } }
  async function search(refresh = false) { await perform(async () => { const result = await api<KeywordSearch>('/subtitles/searches', { keyword: keyword.value, providers: providers.value, refresh }); await router.push({ path: '/subtitles', query: { ...route.query, search: result.id, view: undefined } }); await reload() }) }
  async function download() { await perform(async () => { await api('/subtitles/pool/download', { resources: selectedResources.value }); downloadBatch.value = [...selectedResources.value]; for (const resource of pool.value.resources) if (selectedResources.value.includes(resource.id) && resource.state !== 'ready') { resource.state = 'downloading'; resource.error = '' }; selectedResources.value = []; await reload() }) }
  async function sourceDetails(id:string) { await perform(async()=>{await api('/subtitles/pool/'+id+'/details',{});const resource=pool.value.resources.find(item=>item.id===id)!;resource.detailState='loading';resource.detailError='';await reload()}) }
  async function createFolder(directory: string) { await perform(async () => { const value = await api<FolderTask>('/subtitles/folders', { directory }); await router.push({ path: '/subtitles', query: { folder: value.id } }); receive(value); await reload() }) }
  async function save(skip = false) { await perform(async () => { const value = await api<FolderTask>('/subtitles/folders/' + task.value!.id + '/videos/' + current.value!.id, { revision: task.value!.revision, files: skip ? [] : selectedFiles.value, skip }, 'PUT'); receive(value); notify(skip ? '已跳过此视频' : '字幕分配已保存', 'success'); await reload() }) }
  async function discardSelection() { return !dirty.value || await confirmAction({ title: '放弃当前未保存的选择？', description: '已保存的分配会保留。', confirmLabel: '放弃选择', cancelLabel: '继续分配' }) }
  onBeforeRouteLeave(discardSelection)
  onBeforeRouteUpdate(async to => to.query.folder === route.query.folder || await discardSelection())
  async function navigate(id: string) { if (id === current.value?.id || !await discardSelection()) return; await perform(async () => receive(await api<FolderTask>('/subtitles/folders/' + task.value!.id + '/current', { revision: task.value!.revision, current: id }, 'PUT'))) }
  async function folderAction(action: 'preview' | 'back' | 'rescan' | 'execute') { await perform(async () => { const value = await api<FolderTask>('/subtitles/folders/' + task.value!.id + '/' + action, { revision: task.value!.revision }); if (action !== 'execute') receive(value); await reload(); if (action === 'execute') { await runtime.refreshRecords(); notify('字幕任务已加入队列', 'success') } }) }
  async function removeResource(id: string) { await perform(async () => { if (!await confirmAction({title:'删除此字幕资源？',description:'将删除该资源及已保存的字幕文件，已提交任务不受影响。',confirmLabel:'删除资源',destructive:true})) return; await api('/subtitles/pool/' + id, undefined, 'DELETE'); await reload(); notify('字幕资源已删除', 'success') }) }
  async function removeSearch(id: string) { await perform(async () => { await api('/subtitles/searches/' + id, undefined, 'DELETE'); if (route.query.search === id) await router.replace({ path: '/subtitles', query: { ...route.query, search: undefined } }); await reload() }) }
  async function removeFolder(id: string) { await perform(async () => { await api('/subtitles/folders/' + id, undefined, 'DELETE'); await reload() }) }
  function fileLabel(id: string) { for (const resource of pool.value.resources) { const file = resource.files.find(file => file.id === id); if (file) return file.name } return '已提交字幕' }
  function difference(file: PoolFile) {
    if (!current.value) return ''
    const pattern = /s(\d{1,2})[ ._-]*e(\d{1,3})/i
    const video = name(current.value.path).match(pattern), subtitle = file.name.match(pattern)
    if (video && subtitle && (Number(video[1]) !== Number(subtitle[1]) || Number(video[2]) !== Number(subtitle[2]))) return '集数差异 · 视频 ' + video[0].toUpperCase() + ' / 字幕 ' + subtitle[0].toUpperCase()
    return ''
  }
  function score(file: PoolFile) {
    if (!current.value) return 0
    const video = name(current.value.path).toLowerCase(), subtitle = file.name.toLowerCase()
    const pattern = /s(\d{1,2})[ ._-]*e(\d{1,3})/i
    const videoEpisode = video.match(pattern), subtitleEpisode = subtitle.match(pattern)
    const sameEpisode = videoEpisode && subtitleEpisode && Number(videoEpisode[1]) === Number(subtitleEpisode[1]) && Number(videoEpisode[2]) === Number(subtitleEpisode[2])
    const episode = !videoEpisode ? video.match(/^(\d{1,3})(?:\D|$)/)?.[1] : undefined
    const numberedMatch = episode && subtitle.match(new RegExp('(?:^|[^0-9])0*' + Number(episode) + '(?:[^0-9]|$)'))
    return (sameEpisode ? 100 : numberedMatch ? 30 : 0) + ['1080p', '2160p', 'web-dl', 'bluray'].filter(tag => video.includes(tag) && subtitle.includes(tag)).length * 5
  }
  const poolGroups = computed(() => downloaded.value.map(resource => ({ resource, files: resource.files.filter(file => (language.value === 'all' || file.language === language.value) && (file.name + ' ' + resource.candidate.name).toLocaleLowerCase().includes(fileSearch.value.toLocaleLowerCase())).sort((a, b) => score(b) - score(a)) })).filter(group => group.files.length).sort((a, b) => Math.max(...b.files.map(score)) - Math.max(...a.files.map(score))))
  return { sourceDetails, poolFilter, searchSource, poolSource, searchTabs, poolTabs, sourceResults, sourceDownloaded, sourceResult, searchResources, batchResources, pool, task, folders, busy, loading, dirty, keyword, providers, selectedResources, selectedFiles, fileSearch, language, sources, current, activeSearch, downloaded, draftCount, names, languages, containers, poolGroups, score, difference, fileLabel, receive, reload, search, download, createFolder, save, navigate, folderAction, removeResource, removeSearch, removeFolder }
}
