import type { SupabaseClient } from '@supabase/supabase-js'
import { cache } from 'react'
import { userClient } from './clients'

export async function yesTable(db: SupabaseClient) {
  await db.from('items').select()
  return db.rpc('ping')
}

export function yesTwoCreations(db: SupabaseClient) {
  return db.from('items').select()
}

export function yesDefault(id: number, db = userClient()) {
  return db.from('items').select().eq('id', id)
}

export const yesArrow = (db: SupabaseClient) => db.from('items').select()

export const yesCached = cache(async (db: SupabaseClient) => db.from('items').select())

function yesInner(db: SupabaseClient, ids: number[]): unknown {
  if (ids.length > 1) return yesInner(db, ids.slice(1))
  return ids.map(() => db.from('items').select())
}

function third(db: SupabaseClient) {
  return yesInner(db, [1, 2])
}

function second(db: SupabaseClient) {
  return third(db)
}

export function first(db: SupabaseClient) {
  return second(db)
}

function noFifth(db: SupabaseClient) {
  return db.from('items').select()
}

function fourthOfFive(db: SupabaseClient) {
  return noFifth(db)
}

function thirdOfFive(db: SupabaseClient) {
  return fourthOfFive(db)
}

function secondOfFive(db: SupabaseClient) {
  return thirdOfFive(db)
}

export function firstOfFive(db: SupabaseClient) {
  return secondOfFive(db)
}

export function noCall(db: SupabaseClient) {
  return db.from('items').select()
}

export function noOnlyTests(db: SupabaseClient) {
  return db.from('items').select()
}

export function yesMockInTests(db: SupabaseClient) {
  return db.from('items').select()
}

export function noMock(db: any) {
  return db.from('items').select()
}

export function noOneOther(db: any) {
  return db.rpc('ping')
}

export function noMissing(db?: any) {
  return db.from('items').select()
}

export function noSpread(db: any, id: number) {
  return db.from('items').select().eq('id', id)
}

export function noReassigned(db: any, other: any) {
  if (other) db = other
  return db.from('items').select()
}

export function noPatternWrite(db: any, other: any) {
  ;[db] = [other]
  return db.from('items').select()
}

export function noValue(db: any) {
  return db.from('items').select()
}

export function noComponent(db: any) {
  return db.from('items').select()
}

export async function yesKeys(db: SupabaseClient) {
  await db.from('items').select()
  return db.rpc('ping')
}

export async function yesKeyOfCaller(db: SupabaseClient) {
  await db.from('items').select()
  return db.rpc('ping')
}

export function noAddresses(db: SupabaseClient) {
  return db.from('items').select()
}

export function noSchemas(db: SupabaseClient) {
  return db.from('items').select()
}

export function noAddressOfCaller(db: SupabaseClient) {
  return db.from('items').select()
}

export function yesOneAddressOfCaller(db: SupabaseClient) {
  return db.from('items').select()
}

export function noOtherProject(db: SupabaseClient) {
  return db.from('items').select()
}

export function noOnlyItself(db: any): unknown {
  return db.from('items').select() ?? noOnlyItself(db)
}

export function noCallback(run: (f: (db: SupabaseClient) => unknown) => unknown) {
  return run((db) => db.from('items').select())
}

export class Repository {
  noMethod(db: SupabaseClient) {
    return db.from('items').select()
  }
}

export function yesRenamed(db: SupabaseClient) {
  return db.from('items').select()
}

export default function yesDefaultExport(db: SupabaseClient) {
  return db.from('items').select()
}

export async function yesOverloads(db: SupabaseClient) {
  await db.rpc('find_items', { item_id: 1 })
  return db.rpc('find_items', { prefix: 'a', max_rows: 3 })
}

export function noFunction(supabase: SupabaseClient) {
  return supabase.rpc('missing_function', { a: 1 })
}

export function noArguments(supabase: SupabaseClient) {
  return supabase.rpc('ping', { other: 1 })
}

export function noGrouped(db: any) {
  return db.from('items').select()
}
