const MAX_SIDE_DEFAULT = 1600
const QUALITY_DEFAULT = 0.82

export function isBitmapImage (file: File): boolean {
  return /^image\/(png|jpe?g|webp|bmp)$/i.test(file.type) || /\.(png|jpe?g|webp|bmp)$/i.test(file.name)
}

export async function compressImage (file: File, maxSide = MAX_SIDE_DEFAULT, quality = QUALITY_DEFAULT): Promise<File> {
  try {
    if (!isBitmapImage(file) || file.type === 'image/gif') return file
    const src = await decode(file)
    const w0 = 'width' in src ? src.width : 0
    const h0 = 'height' in src ? src.height : 0
    if (w0 <= 0 || h0 <= 0) return file
    const scale = Math.min(1, maxSide / Math.max(w0, h0))

    if (scale >= 1 && (file.type === 'image/jpeg' || file.type === 'image/webp')) return file
    const w = Math.max(1, Math.round(w0 * scale))
    const h = Math.max(1, Math.round(h0 * scale))
    const canvas = document.createElement('canvas')
    canvas.width = w
    canvas.height = h
    const ctx = canvas.getContext('2d')
    if (!ctx) return file
    // JPEG 无透明通道：透明区域铺白底，避免变黑
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(0, 0, w, h)
    ctx.drawImage(src, 0, 0, w, h)
    const blob = await new Promise<Blob | null>(res => canvas.toBlob(res, 'image/jpeg', quality))
    if (!blob || blob.size >= file.size) return file
    const name = file.name.replace(/\.[^.]+$/, '') + '.jpg'
    return new File([blob], name, { type: 'image/jpeg', lastModified: Date.now() })
  } catch {
    return file
  }
}

async function decode (file: File): Promise<ImageBitmap | HTMLImageElement> {
  if (typeof createImageBitmap === 'function') {
    try {
      return await createImageBitmap(file)
    } catch {  }
  }
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file)
    const img = new Image()
    img.onload = () => {
      URL.revokeObjectURL(url)
      resolve(img)
    }
    img.onerror = err => {
      URL.revokeObjectURL(url)
      reject(err)
    }
    img.src = url
  })
}
