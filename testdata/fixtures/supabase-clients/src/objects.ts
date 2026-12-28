import type { SupabaseClient } from '@supabase/supabase-js'
import { asyncClient, fake, userClient } from './clients'

type Options = { supabase: SupabaseClient; id: number }

export function yesUnpacked({ supabase, id }: Options) {
  return supabase.from('items').select().eq('id', id)
}

export async function yesUnpackedName({ supabase: db }: Options) {
  await db.rpc('find_items', { prefix: 'b' })
  return db.from('items').select()
}

export function yesMember(options: Options) {
  return options.supabase.from('items').select()
}

export function noUnpackedMock({ supabase }: { supabase: any }) {
  return supabase.from('items').select()
}

export function noUnpackedSpread({ supabase }: { supabase: any }) {
  return supabase.from('items').select()
}

export function noUnpackedMissing({ supabase }: { supabase?: any }) {
  return supabase.from('items').select()
}

export function noMemberWritten(options: { written: any }) {
  options.written = fake
  return options.written.from('items').select()
}

export async function requireUser(ok = true) {
  if (!ok) return { ok: false as const, status: 401 }
  const supabase = await asyncClient()
  return { ok: true as const, supabase, id: 1 }
}

export async function requireAdmin() {
  const ctx = await requireUser()
  if (!ctx.ok) throw new Error('no user')
  return ctx
}

export async function yesReturned() {
  const ctx = await requireUser()
  if (!ctx.ok) return null
  await ctx.supabase.rpc('ping')
  return ctx.supabase.from('items').select()
}

export async function yesDestructured() {
  const { supabase, id } = (await requireAdmin()) as any
  return supabase.from('items').select().eq('id', id)
}

export async function yesTakenFromConst() {
  const guard = await requireUser()
  if (!guard.ok) return null
  const { supabase } = guard
  return supabase.from('items').select()
}

export async function yesPassedOn(rest: any) {
  const ctx = (await requireUser()) as any
  yesMember(ctx)
  yesUnpacked({ supabase: userClient(), id: 1 })
  yesUnpackedName({ supabase: userClient(), id: 1 })
  noUnpackedMock({ supabase: fake })
  noUnpackedSpread({ supabase: userClient(), ...rest })
  noUnpackedMissing({})
  noMemberWritten({ written: userClient() })
  return ctx.supabase.from('items').select()
}

export async function noNotAwaited() {
  const ctx = requireUser() as any
  return ctx.supabase.from('items').select()
}

function maybeMock(mock: boolean) {
  if (mock) return { client: fake }
  return { client: userClient() }
}

export function noOtherResult() {
  const it = maybeMock(false)
  return it.client.from('items').select()
}

function innerName(pick: boolean) {
  const inner = userClient()
  if (pick) {
    const inner = fake
    return { inner }
  }
  return { inner }
}

export function noInnerBlock() {
  const it = innerName(true)
  return it.inner.from('items').select()
}

function writable() {
  return { changed: userClient() as any }
}

export function noWrittenMember() {
  const it = writable()
  it.changed = fake
  return it.changed.from('items').select()
}

const o5 = () => ({ far: userClient() })
const o4 = () => { const o = o5(); return o }
const o3 = () => { const o = o4(); return o }
const o2 = () => { const o = o3(); return o }
const o1 = () => { const o = o2(); return o }

export function noTooFar() {
  const it = o1()
  return it.far.from('items').select()
}

export function noPatternWritten({ changed }: { changed: any }) {
  return changed.from('items').select()
}

noPatternWritten({ changed: userClient() })
