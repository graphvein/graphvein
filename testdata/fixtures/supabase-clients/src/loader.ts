import { userClient } from './clients'

export async function load() {
  const { noLoaded } = await import('./loaded')
  return noLoaded(userClient())
}
