import axios from 'axios';

const http = axios.create({ baseURL: '/api' });

// Options of a function that other code writes.
const redirect = (config: { baseURL?: string }) => { config.baseURL = '/v2'; };
export const redirected = () => {
  const config = {};
  redirect(config);
  return http.get('/items', config);
};
const count = (config: { timeout: number }) => config.timeout + 1;
export const countedItems = () => {
  const config = { timeout: 5 };
  count(config);
  return http.get('/items', config);
};

// The method and the address under a condition, and after a spread.
export const posted = (save = true) => http.request({ url: '/items', ...(save ? { method: 'post' } : {}) });
export const moved = (old = true) => http.request({ url: '/items', ...(old ? { url: '/items/7' } : {}) });
const removing = { method: 'delete' };
export const removed = () => http.request({ url: '/items/7', ...removing });
export const kept = () => http.request({ ...removing, url: '/items', method: 'get' });
