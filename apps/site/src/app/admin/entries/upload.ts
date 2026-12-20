import { imageUploadTicket } from '../actions'

export const MAX_IMAGE_BYTES = 10 * 1024 * 1024

export const uploadedImageName = async (file: File) => {
  const { ticket, url } = await imageUploadTicket()
  const response = await fetch(url, {
    method: 'POST',
    headers: { Authorization: `Ticket ${ticket}`, 'Content-Type': file.type },
    body: file
  })
  const body = (await response.json().catch(() => ({}))) as { name?: string; error?: string }
  if (!response.ok || !body.name) throw new Error(body.error ?? `upload failed: ${response.status}`)
  return body.name
}
