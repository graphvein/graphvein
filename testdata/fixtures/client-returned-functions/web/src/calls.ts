import { Client, below, build, deep, either, from, get, kept, later, laterToo, noted, open, posting, same, send, spread, under, waits, written } from './helpers';

const client = new Client();

// The outer call alone gives no path.
export const outerGet = () => get('/items');
export const outerFrom = () => from('/items');
export const outerUnder = () => under('/api/items');
export const outerSame = () => same('/items');
export const outerOpen = () => open('/items');
export const outerBelow = () => below('/api/items');
export const outerMethod = () => client.at('/items');
export const outerField = () => client.to('/items');

// Both calls.
export const bothGet = () => get('/api')('/items');
export const bothFrom = () => from('/api')('/items');
export const bothUnder = () => under('/api')('items/7');
export const bothSend = () => send('POST')('/api/items');
export const bothSame = () => same('/api/items')('/items');
export const bothOpen = () => open('/x')('/items');
export const bothBuild = () => build('')('/items');
export const bothPosting = () => posting('/api')('/items', {});
export const bothMethod = () => client.at('/api')('/items');
export const bothNoted = () => noted('/api')('/items');

// The outer function's own path.
export const thunk = () => later('/api/items');
export const thunkRun = () => laterToo('/api/items')();

// Not read.
const api = kept('/api');
export const keptCall = () => api('/items');
export const deepCall = () => deep('/api')('v1')('/items');
export const deepOuter = () => deep('/items')('/items');
export const waitsCall = async () => (await waits('/api'))('/items');
export const eitherCall = () => either('/api')('/items');
export const writtenCall = () => written('/api')('/items');
const parts: [string] = ['/items'];
export const spreadCall = () => spread('/api')(...parts);
