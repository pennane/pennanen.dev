import type { ImageDestination, PresignedImage, SleevePhotoNames } from '../../../lib/log/types'
import { presignImages } from '../actions'

export const MAX_IMAGE_BYTES = 10 * 1024 * 1024

const DISPLAY_LONGEST_SIDE = 800
const DISPLAY_QUALITY = 0.85
const SHOWN_QUALITY = 0.92
const SHOWN_LONGEST_SIDE = 3000
const JPEG = 'image/jpeg'
const PNG = 'image/png'
const WEBP = 'image/webp'
const GIF = 'image/gif'

const EXTENSIONS: Record<string, string> = {
  'image/jpeg': 'jpg',
  'image/png': 'png',
  'image/webp': 'webp',
  'image/gif': 'gif'
}

const hex = (bytes: ArrayBuffer) =>
  [...new Uint8Array(bytes)].map((byte) => byte.toString(16).padStart(2, '0')).join('')

const nameOf = async (blob: Blob) => {
  const extension = EXTENSIONS[blob.type]
  if (!extension) throw new Error('not a jpg, png, webp or gif')
  return `${hex(await crypto.subtle.digest('SHA-256', await blob.arrayBuffer()))}.${extension}`
}

const redrawn = async (file: Blob, longestSide: number, type: string, quality: number) => {
  const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
  const scale = Math.min(1, longestSide / Math.max(bitmap.width, bitmap.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(bitmap.width * scale))
  canvas.height = Math.max(1, Math.round(bitmap.height * scale))
  const context = canvas.getContext('2d')
  if (!context) throw new Error('no canvas to redraw the image with')
  context.fillStyle = '#fff'
  context.fillRect(0, 0, canvas.width, canvas.height)
  context.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
  bitmap.close()
  const blob = await new Promise<Blob | null>((resolve) =>
    canvas.toBlob(resolve, type, quality)
  )
  if (!blob || blob.size === 0) throw new Error('could not redraw the image')
  return blob
}

const displayCopyOf = (file: Blob) => redrawn(file, DISPLAY_LONGEST_SIDE, JPEG, DISPLAY_QUALITY)

const withoutMetadata = async (file: File) => {
  if (file.type === GIF) return file
  const redrawnAs = async (type: string) =>
    redrawn(file, SHOWN_LONGEST_SIDE, type, SHOWN_QUALITY)
  if (file.type === JPEG || file.type === PNG) return redrawnAs(file.type)
  const asWebP = await redrawnAs(WEBP)
  return asWebP.type === WEBP ? asWebP : redrawnAs(JPEG)
}

const put = async ({ url, contentType }: PresignedImage, blob: Blob) => {
  const response = await fetch(url, {
    method: 'PUT',
    headers: { 'Content-Type': contentType },
    body: blob
  })
  if (!response.ok) throw new Error(`upload failed: ${response.status}`)
}

type Upload = { blob: Blob; destination: ImageDestination }

const putAll = async (uploads: Upload[]) => {
  const names = await Promise.all(uploads.map(({ blob }) => nameOf(blob)))
  const presigned = await presignImages(
    uploads.map(({ destination }, i) => ({ name: names[i], destination }))
  )
  await Promise.all(presigned.map((target, i) => put(target, uploads[i].blob)))
  return names
}

export const uploadedImageName = async (file: File) =>
  (await putAll([{ blob: await withoutMetadata(file), destination: 'shown' }]))[0]

export const uploadedSleevePhoto = async (file: File): Promise<SleevePhotoNames> => {
  const [original, display] = await putAll([
    { blob: file, destination: 'original' },
    { blob: await displayCopyOf(file), destination: 'shown' }
  ])
  return { original, display }
}
