import { fetchData, getUnauthedData, sendPlain } from './api';

const ITEMS = '/t125-do-items';
const SHARED = { method: 'PUT' };

export function list() { return fetchData(ITEMS); }
export function create() { return fetchData(ITEMS, { data: { a: 1 }, method: 'POST', auth: true }); }
export function update() { const data = { a: 2 }; return fetchData(ITEMS, { data, method: 'PUT' }); }
export function remove() { return fetchData(`${ITEMS}`, { method: 'DELETE', auth: false }); }
export function lower() { return fetchData(ITEMS, { method: 'delete' }); }
export function undef() { return fetchData(ITEMS, { method: undefined }); }
export function unauthed() { return getUnauthedData(ITEMS); }
export function unauthedPost() { return getUnauthedData(ITEMS, { method: 'POST', data: { a: 3 } }); }
export function plain() { return sendPlain(ITEMS); }
export function plainPatch() { return sendPlain(ITEMS, { method: 'PATCH' }); }
export function getWithBody() { return fetchData(ITEMS, { data: { a: 1 } }); }
export function nullMethod() { return sendPlain(ITEMS, { method: null as any }); }
export function unknownOptions(o: any) { return fetchData(ITEMS, o); }
export function constOptions() { return fetchData(ITEMS, SHARED); }
