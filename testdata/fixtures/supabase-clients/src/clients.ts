import { createClient } from '@supabase/supabase-js'

export function userClient() {
  return createClient(process.env.SUPABASE_URL!, process.env.SUPABASE_ANON_KEY!)
}

// The same address and key as userClient, created in another place.
export function sameUserClient() {
  return createClient(process.env.SUPABASE_URL!, process.env.SUPABASE_ANON_KEY!)
}

export function adminClient() {
  return createClient(process.env.SUPABASE_URL!, process.env.SUPABASE_SERVICE_ROLE_KEY!)
}

// The address is fixed; only the key comes from the caller.
export function clientWithKey(key: string) {
  return createClient(process.env.SUPABASE_URL!, key)
}

export function archiveClient() {
  return createClient(process.env.ARCHIVE_URL!, process.env.SUPABASE_ANON_KEY!)
}

export function schemaClient() {
  return createClient(process.env.SUPABASE_URL!, process.env.SUPABASE_ANON_KEY!, { db: { schema: 'private' } })
}

export function clientFor(url: string) {
  return createClient(url, process.env.SUPABASE_ANON_KEY!)
}

export async function asyncClient() {
  return createClient(process.env.SUPABASE_URL!, process.env.SUPABASE_ANON_KEY!)
}

// The methods of a Supabase client on an object of another kind.
export const fake: any = { from: () => fake, rpc: () => fake, select: () => fake }
