import type { Metadata } from './features/extraction/model'
export interface MediaFile {
  metadata: Metadata
  path: string
  size: number
  mtime: string
  season: number
  episodes: number[]
}
export interface Entry {
  tmdbId: number
  type: 'tv' | 'movie'
  title: string
  originalTitle: string
  year: number
  overview: string
  posterPath: string
}
export interface Season {
  number: number
  name: string
  count: number
}
export interface Episode {
  number: number
  name: string
  season: number
  airDate: string
}
export interface Category {
  name: string
  type?: string
  countries: string[]
  genres: string[]
  yearMin?: number
  yearMax?: number
}
export type Purpose = 'organize' | 'scrape' | 'subtitle'
export interface SubtitleSource { provider: string; enabled: boolean; username: string; hasKey: boolean; hasPassword: boolean }
export interface SubtitleSourceDraft extends SubtitleSource { key: string; password: string; clearKey: boolean; clearPassword: boolean }
export interface Settings {
 subtitleSources: SubtitleSource[]
  version: number
  sourceRoot: string
  targetRoot: string
  proxyURL: string
  language: string
  hasToken: boolean
  roots: string[]
  rules: {
    movieFolder: string
    movieFile: string
    tvFolder: string
    tvFile: string
    categories: Category[]
  }
}
export interface PreviewRow {
  source: string
  target: string
  season: number
  episodes: number[]
  artifacts: string[]
  issues: string[]
  action: 'create' | 'skip' | 'overwrite'
}
export type DuplicatePolicy = 'error' | 'skip' | 'overwrite'
export interface Preview {
  id: string
  title: string
  mode: string
  duplicatePolicy: DuplicatePolicy
  rows: PreviewRow[]
  required: number
  issues: string[]
}
export interface Operation {
  kind: string
  source: string
  target: string
  status: string
  error: string
  durationMs: number | null
  speedBps: number | null
  owner: string
  replaceIdentity?: string
}
export interface Run {
  id: string
  title: string
  mode: string
  state: string
  created: string
  error: string
  completed: number
  total: number
  undo: boolean
  ops?: Operation[]
  batchId?: string
  purpose: Purpose
}
export interface MediaLayout { workDir: string; seasonDir: string; moviePrefix: boolean; manual: boolean }
export interface MediaMapping {
  layout: MediaLayout
  path: string
  source: string
  type: 'movie' | 'tv'
  tmdbId: number
  season: number
  episodes: number[]
  state: 'pending' | 'completed' | 'failed' | 'unavailable' | 'queued' | 'running'
}
export interface ScrapeWork {
  type: 'movie' | 'tv'
  tmdbId: number
  representative: string
  total: number
  pending: number
  failed: number
  completed: number
}
export interface ScrapeWorkPage {
  items: ScrapeWork[]
  nextCursor: string
}
export type ScrapeContent = 'all' | 'nfo' | 'images'
export interface PosterChoice {
  id: string
  title: string
  targets: string[]
  candidates: { path: string; language: string; score: number; votes: number; kind: string }[]
  selected: string
  skipped: boolean
}
export interface ScrapePreview {
  posters: PosterChoice[]
  groups?: ScrapePreview[]
  content: ScrapeContent
  onlyMissing: boolean
  skipped: string[]
  id: string
  title: string
  type: string
  tmdbId: number
  targets: string[]
  artifacts: string[]
  issues: string[]
  required: number
}
export interface EpisodeBasis {
 kind: 'manual' | 'suggestion' | 'candidate' | 'digits'
 traceId?: string
 candidateId?: string
 sourceId?: string
 index: number
 pattern?: string
 offset: number
}
export interface Confirmation {
 source: 'user' | 'registration'
 at: string
 identity: string
 size: number
 mTime: number
 type: 'movie' | 'tv'
 tmdbId: number
 season: number
 episodes: number[]
 basis: EpisodeBasis
}
export interface ConfirmItem {
 path: string
 type: 'movie' | 'tv'
 tmdbId: number
 season: number
 episodes: number[]
 basis: EpisodeBasis
}
export interface RecognitionItem extends MediaFile {
 confirmation?: Confirmation | null
  layout?: MediaLayout
  execution?: FileExecution
  traceId?: string
  group: string
  entry: Entry | null
  state: 'pending' | 'reidentifying' | 'ready' | 'review' | 'unmatched' | 'failed'
  reason: string
  selected: boolean
  removed: boolean
  edited?: boolean
}
export interface Recognition {
  purpose: Purpose
  id: string
  revision: number
  state: string
  paths: string[]
  items: RecognitionItem[]
  completed: number
  total: number
  error: string
  created: string
}
export interface Batch {
  id: string
  runs: Run[]
  active: boolean
  state: string
  position: number
}
export interface BatchPreview extends Preview {
  groups: (Preview & { type: string; tmdbId: number })[]
}

export interface RunPage { items: Run[]; total: number; page: number }

export interface FileExecution {runId: string; state: string; locked: boolean; completed: boolean; manualReview: boolean}
export interface LaneStatus {current: Run | null; queued: number; queuedBatches: number; waitReason: string}
export interface QueueStatus {active: boolean; recognizing: boolean; revision: number; organize: LaneStatus; scrape: LaneStatus; subtitle: LaneStatus}
