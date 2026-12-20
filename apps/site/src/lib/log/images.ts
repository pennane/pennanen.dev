import { logImagesURL } from './env'

export const UPLOADED_IMAGE_PREFIX = '/log/images/'

export const publicImageURL = (src: string) =>
  src.startsWith(UPLOADED_IMAGE_PREFIX)
    ? `${logImagesURL()}/${src.slice(UPLOADED_IMAGE_PREFIX.length)}`
    : src

export const storedImageURL = (name: string) => publicImageURL(`${UPLOADED_IMAGE_PREFIX}${name}`)
