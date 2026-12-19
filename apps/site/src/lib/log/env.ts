export const requiredEnv = (name: string) => {
  const value = process.env[name]
  if (!value) throw new Error(`${name} is not set`)
  return value
}

export const logImagesURL = () => {
  const value = process.env.LOG_IMAGES_URL
  if (!value) throw new Error('LOG_IMAGES_URL is not set')
  return value
}
