import axios from 'axios';

const paged = (url: string) => `${url}${url.includes('?') ? '&' : '?'}page=2`;
const offset = (url: string) => url + (url.indexOf('?') === -1 ? '?' : '&') + 'offset=9';
export const searchPaged = () => axios.get(paged('/api/items/search'));
export const listPaged = () => axios.get(paged('/api/items?sort=name'));
export const getPaged = (id: string) => axios.get(paged(`/api/items/${id}`));
export const searchOffset = () => axios.get(offset('/api/items/search'));
export const historyOffset = (id: string) => axios.get(offset(`/api/items/${id}/history`));
const limited = (url: string) => `${url}${!url.includes('?') ? '?' : '&'}limit=1`;
export const searchLimited = () => axios.get(limited('/api/items/search'));
