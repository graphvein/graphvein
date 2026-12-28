export function noLoaded(db: any) {
  return db.from('items').select()
}
