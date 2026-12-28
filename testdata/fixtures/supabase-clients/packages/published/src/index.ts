import { createClient, type SupabaseClient } from '@supabase/supabase-js'

export function yesPublished(db: SupabaseClient) {
  return db.from('notes').select()
}

export function yesPublishedCall({ db }: { db: SupabaseClient }) {
  return db.rpc('tick')
}

// Checked by its own creation, so the link does not rest on other callers.
export function yesPublishedOwn(db: SupabaseClient) {
  const own = createClient(process.env.URL!, process.env.KEY!)
  own.from('notes').select()
  return db.from('notes').select()
}

function yesPrivate(db: SupabaseClient) {
  return db.from('notes').select()
}

export function run() {
  const db = createClient(process.env.URL!, process.env.KEY!)
  yesPublished(db)
  yesPublishedCall({ db })
  yesPublishedOwn(db)
  return yesPrivate(db)
}
