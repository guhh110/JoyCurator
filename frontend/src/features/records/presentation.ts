export const modeNames: Record<string, string> = {
  copy: '复制',
  move: '移动',
  hardlink: '硬链接',
  scrape: '刮削',
  subtitle: '字幕刮削',
}
export const kindNames: Record<string, string> = {
  video: '视频',
  subtitle: '字幕',
  subtitle_download: '下载字幕',
  nfo: 'NFO',
  image: '图片',
}
export const states: Record<string, string> = {
  queued: '等待中',
  running: '进行中',
  completed: '已完成',
  failed: '部分失败',
  cancelled: '已取消',
  interrupted: '已中断',
  undone: '已撤销',
  pending: '等待中',
  published: '已写入',
  staged: '待发布',
  preparing: '处理中',
  cleanup: '清理中',
  manual_review: '需人工确认',
  undoing: '撤销中',
}
export function date(value: string) {
  return new Date(value).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export const recordStateOptions = [
  { value: '', label: '全部状态' },
  ...['queued', 'running', 'completed', 'failed', 'cancelled', 'interrupted', 'undone']
    .map(value => ({ value, label: states[value]! })),
]
export function recordState(value: unknown): string {
  return typeof value === 'string' && recordStateOptions.some(option => option.value === value) ? value : ''
}
export function operationNeedsAttention(op: { status: string; error: string }, runState: string) {
  return !!op.error || ['failed', 'manual_review'].includes(op.status) ||
    (!['running', 'queued'].includes(runState) && ['preparing', 'staged', 'published', 'cleanup', 'undoing'].includes(op.status))
}

export function operationTiming(op: { durationMs: number | null; speedBps: number | null }) {
  if (op.durationMs == null) return ''
  const duration = op.durationMs < 1 ? '<1 毫秒'
    : op.durationMs < 1000 ? `${Math.round(op.durationMs)} 毫秒`
      : `${(op.durationMs / 1000).toFixed(1)} 秒`
  const speed = op.speedBps == null ? '—' : `${(op.speedBps / 1_000_000).toFixed(1)} MB/s`
  return `${duration} · ${speed}`
}
