import { api, bad, other } from './assigned';

export const listItems = () => api.get('/items');
export const listBad = () => bad.get('/items');
export const listOther = () => other.get('/items');
