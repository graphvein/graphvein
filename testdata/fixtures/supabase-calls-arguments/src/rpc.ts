import { createClient } from '@supabase/supabase-js'

const supabase = createClient(process.env.SUPABASE_URL!, process.env.SUPABASE_ANON_KEY!)

export function yesOne() {
  return supabase.rpc('one', { a: 1 })
}

export function yesTwo() {
  return supabase.rpc('two', { a: 1, b: 2 })
}

export function noMissing() {
  return supabase.rpc('two', { a: 1 })
}

export function noUnknown() {
  return supabase.rpc('one', { a: 1, other: 2 })
}

export function noObjectAtAll() {
  return supabase.rpc('one')
}

export function noUndefinedObject() {
  return supabase.rpc('one', undefined)
}

export function noEmptyObject() {
  return supabase.rpc('one', {})
}

export function noUndefinedValue() {
  return supabase.rpc('two', { a: 1, b: undefined })
}

export function yesUndefinedOther() {
  return supabase.rpc('one', { a: 1, other: undefined })
}

export function noAsserted() {
  return supabase.rpc('two', { a: 1 } as any)
}

export function noSatisfied() {
  return supabase.rpc('two', { a: 1 } satisfies object)
}

export function noNegative() {
  return supabase.rpc('one', { a: 1, other: -1 })
}

export function noNew() {
  return supabase.rpc('one', { a: 1, other: new Date(0) })
}

export function noSum() {
  return supabase.rpc('one', { a: 1, other: 1 + 1 })
}

export function noConcatenation() {
  return supabase.rpc('one', { a: 1, other: 'a' + 'b' })
}

export function noComparison() {
  return supabase.rpc('one', { a: 1, other: 1 === 1 })
}

export function noAssertedValue() {
  return supabase.rpc('one', { a: 1, other: 2 as number })
}

export function yesDefault() {
  return supabase.rpc('page')
}

export function yesDefaultSent() {
  return supabase.rpc('page', { size: 5 })
}

export function noDefaultUnknown() {
  return supabase.rpc('page', { limit: 5 })
}

export function yesNone() {
  return supabase.rpc('none')
}

export function yesNoneEmpty() {
  return supabase.rpc('none', {})
}

export function noNoneSent() {
  return supabase.rpc('none', { a: 1 })
}

export function yesFolded() {
  return supabase.rpc('folded', { userid: 1 })
}

export function noFolded() {
  return supabase.rpc('folded', { userId: 1 })
}

export function yesQuoted() {
  return supabase.rpc('quoted', { userId: 1 })
}

export function noQuoted() {
  return supabase.rpc('quoted', { userid: 1 })
}

export function yesQuotedKey() {
  return supabase.rpc('quoted', { 'userId': 1 })
}

export function yesVariadic() {
  return supabase.rpc('total', { first: 1, rest: [2, 3] })
}

export function noVariadicMissing() {
  return supabase.rpc('total', { first: 1 })
}

export function noVariadicUnknown() {
  return supabase.rpc('total', { first: 1, rest: [2], other: 1 })
}

export function yesResult() {
  return supabase.rpc('with_result', { a: 1 })
}

export function noResult() {
  return supabase.rpc('with_result', { a: 1, doubled: 2 })
}

export function yesBothWays() {
  return supabase.rpc('both_ways', { a: 1 })
}

export function yesWholeJson() {
  return supabase.rpc('whole_json', { any: 1 })
}

export function yesWholeJsonEmpty() {
  return supabase.rpc('whole_json')
}

export function noWholeJsonGet() {
  return supabase.rpc('whole_json', { any: 1 }, { get: true })
}

export function noWholeText() {
  return supabase.rpc('whole_text', { any: 1 })
}

export function noHalfNamed() {
  return supabase.rpc('half_named', { b: 1 })
}

export function yesNamedJson() {
  return supabase.rpc('named_json', { data: { any: 1 } })
}

export function noNamedJson() {
  return supabase.rpc('named_json', { any: 1 })
}

export function yesGet() {
  return supabase.rpc('two', { a: 1, b: 2 }, { get: true })
}

export function noGet() {
  return supabase.rpc('two', { a: 1 }, { get: true })
}

export function yesFindOne() {
  return supabase.rpc('find', { a: 1 })
}

export function yesFindTwo() {
  return supabase.rpc('find', { a: 1, b: 2 })
}

export function yesFindUndefined() {
  return supabase.rpc('find', { a: 1, b: undefined })
}

export function noFindNone() {
  return supabase.rpc('find')
}

export function noFindUnknown() {
  return supabase.rpc('find', { a: 1, other: 2 })
}

export function yesTakeWhole() {
  return supabase.rpc('take', { event: 1, at: 2 })
}

export function yesTakeEmpty() {
  return supabase.rpc('take')
}

export function noTakeGet() {
  return supabase.rpc('take', { event: 1, at: 2 }, { get: true })
}

export function yesTakeCounted() {
  return supabase.rpc('take', { event: 1, at: 2 }, { count: 'exact' })
}

export function noOutFirst() {
  return supabase.rpc('out_first', { a: 1 })
}

export function noNull() {
  return supabase.rpc('one', null)
}

export function yesHead() {
  return supabase.rpc('one', { a: 1 }, { head: true })
}

export function noHead() {
  return supabase.rpc('one', { b: 1 }, { head: true })
}

export function noList() {
  return supabase.rpc('two', [{ a: 1 }])
}

export function yesList() {
  return supabase.rpc('two', [{ a: 1, b: 2 }])
}
