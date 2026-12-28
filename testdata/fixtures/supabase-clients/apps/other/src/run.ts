import { createClient } from '@supabase/supabase-js'
import { noOtherProject } from '../../../src/parameters'

export function run() {
  return noOtherProject(createClient(process.env.SUPABASE_URL!, process.env.SUPABASE_ANON_KEY!))
}
