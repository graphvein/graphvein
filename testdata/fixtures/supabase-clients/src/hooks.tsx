import { cache, createContext, useContext, useMemo, useRef, useState } from 'react'
import { createClient } from '@supabase/supabase-js'
import { fake, userClient } from './clients'

export function useSupabase() {
  return useMemo(() => userClient(), [])
}

export function useOwn() {
  return useSupabase()
}

const cachedClient = cache(async () => createClient(process.env.SUPABASE_URL!, process.env.SUPABASE_ANON_KEY!))

export function yesHook() {
  const supabase = useSupabase()
  return () => supabase.from('items').select()
}

export function yesSeveral() {
  const supabase = useOwn()!
  return () => supabase.from('items').select()
}

export function yesState() {
  const [supabase] = useState(() => userClient())
  return () => supabase.from('items').select()
}

export async function yesCache() {
  const supabase = await cachedClient()
  return supabase.from('items').select()
}

export function noStateSetter() {
  const [supabase, setSupabase] = useState<any>(() => userClient())
  return () => {
    setSupabase(fake)
    return supabase.from('items').select()
  }
}

export function noMemoMock() {
  const supabase = useMemo(() => fake, [])
  return () => supabase.from('items').select()
}

export function noRef() {
  const ref = useRef<any>(userClient())
  return () => ref.current.from('items').select()
}

const Context = createContext<any>(null)

export function noContext() {
  const supabase = useContext(Context)
  return () => supabase.from('items').select()
}

const h5 = () => userClient()
const h4 = () => h5()
const h3 = () => h4()
const h2 = () => h3()
const h1 = () => h2()

export function noTooManyHooks() {
  return h1().from('items').select()
}
