import type { PresignedImage, SleevePhotoNames } from '../../../lib/log/types'
import { presignImages } from '../actions'

export const MAX_IMAGE_BYTES = 10 * 1024 * 1024

const DISPLAY_LONGEST_SIDE = 800
const DISPLAY_QUALITY = 0.85
const DISPLAY_TYPE = 'image/jpeg'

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

const displayCopyOf = async (file: Blob) => {
  const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
  const scale = Math.min(1, DISPLAY_LONGEST_SIDE / Math.max(bitmap.width, bitmap.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(bitmap.width * scale))
  canvas.height = Math.max(1, Math.round(bitmap.height * scale))
  const context = canvas.getContext('2d')
  if (!context) throw new Error('no canvas to make the display size with')
  context.fillStyle = '#fff'
  context.fillRect(0, 0, canvas.width, canvas.height)
  context.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
  bitmap.close()
  const blob = await new Promise<Blob | null>((resolve) =>
    canvas.toBlob(resolve, DISPLAY_TYPE, DISPLAY_QUALITY)
  )
  if (!blob) throw new Error('could not make the display size')
  return blob
}

const put = async ({ url, contentType }: PresignedImage, blob: Blob) => {
  const response = await fetch(url, {
    method: 'PUT',
    headers: { 'Content-Type': contentType },
    body: blob
  })
  if (!response.ok) throw new Error(`upload failed: ${response.status}`)
}

const putAll = async (blobs: Blob[]) => {
  const names = await Promise.all(blobs.map(nameOf))
  const presigned = await presignImages(names)
  await Promise.all(presigned.map((target) => put(target, blobs[names.indexOf(target.name)])))
  return names
}

export const uploadedImageName = async (file: File) => (await putAll([file]))[0]

export const uploadedSleevePhoto = async (file: File): Promise<SleevePhotoNames> => {
  const [original, display] = await putAll([file, await displayCopyOf(file)])
  return { original, display }
}
