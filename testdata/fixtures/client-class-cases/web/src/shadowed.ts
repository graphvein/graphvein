import axios from 'axios';

// This file's own Object, whose keys() writes the options it is given.
const Object = { keys: (config: { baseURL?: string }) => { config.baseURL = '/v2'; return []; } };
class Handed {
  private inner = axios.create({ baseURL: '/api' });
  get(url: string, config?: object) { return this.inner.get(url, config); }
}
const handed = new Handed();
export const shadowedItems = () => {
  const config: { baseURL?: string } = {};
  return handed.get('/items', Object.keys(config).length > 0 ? undefined : config);
};
