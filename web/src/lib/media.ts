export const IMAGE_EXTS = ['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp', 'ico', 'avif', 'svg']

export const VIDEO_EXTS = ['mp4', 'webm', 'mov', 'm4v', 'mkv', 'avi', '3gp', 'flv', 'ogv']

export const AUDIO_EXTS = ['mp3', 'm4a', 'ogg', 'wav', 'aac', 'flac', 'webm']

export const PDF_EXTS = ['pdf']

export const TEXT_EXTS = [
  'txt', 'text', 'md', 'markdown', 'log', 'json', 'jsonl', 'ndjson',
  'xml', 'yaml', 'yml', 'ini', 'conf', 'cfg', 'toml', 'properties', 'env',
  'csv', 'tsv', 'srt', 'vtt', 'lrc',
  'js', 'mjs', 'cjs', 'ts', 'tsx', 'jsx', 'vue', 'css', 'scss', 'sass', 'less',
  'html', 'htm', 'xml', 'svg', 'py', 'java', 'kt', 'kts', 'c', 'h', 'cpp', 'hpp', 'cc',
  'cs', 'go', 'rs', 'php', 'rb', 'swift', 'dart', 'lua', 'r', 'm', 'sh', 'bash', 'zsh',
  'bat', 'cmd', 'ps1', 'sql', 'gradle', 'gitignore', 'dockerfile', 'tex',
]

export type PreviewKind = 'image' | 'video' | 'audio' | 'pdf' | 'text' | 'unsupported'

export function extOfName (fileName?: string | null): string {
  const n = (fileName ?? '').toLowerCase()
  const i = n.lastIndexOf('.')
  return i > 0 ? n.slice(i + 1) : ''
}

function baseNameOf (fileName?: string | null): string {
  const n = (fileName ?? '').toLowerCase().replace(/\\/g, '/')
  const i = n.lastIndexOf('/')
  return i >= 0 ? n.slice(i + 1) : n
}

export function previewKindOf (fileName?: string | null): PreviewKind {
  const ext = extOfName(fileName)
  if (PDF_EXTS.includes(ext)) return 'pdf'
  if (IMAGE_EXTS.includes(ext)) return 'image'
  if (VIDEO_EXTS.includes(ext)) return 'video'
  if (AUDIO_EXTS.includes(ext)) return 'audio'
  if (TEXT_EXTS.includes(ext)) return 'text'
  const base = baseNameOf(fileName)
  if (base === 'dockerfile' || base === 'makefile' || base === '.gitignore' || base === '.env') return 'text'
  return 'unsupported'
}

export function isPreviewableFile (fileName?: string | null): boolean {
  return previewKindOf(fileName) !== 'unsupported'
}

export function mediaKindOf (fileName?: string | null): 'video' | 'audio' | 'image' {
  const ext = extOfName(fileName)
  if (VIDEO_EXTS.includes(ext)) return 'video'
  if (AUDIO_EXTS.includes(ext)) return 'audio'
  return 'image'
}
