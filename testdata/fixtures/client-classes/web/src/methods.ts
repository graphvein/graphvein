import axios, { type AxiosInstance, type AxiosRequestConfig } from 'axios';

const options = { baseURL: '/api', timeout: 1000 };

// The class of the application's requests: its options are a constant the
// one `new` hands over.
class Http {
  instance: AxiosInstance;
  constructor(config: AxiosRequestConfig) {
    this.instance = axios.create(config);
  }
  get(url: string, config?: AxiosRequestConfig) { return this.instance.get(url, config); }
  post(url: string, data?: unknown) { return this.instance.post(url, data); }
  tagged(url: string) { return this.instance.get(url + '/tag'); }
  counted(url: string) { url = `${url}/count`; return this.instance.get(url); }
}
export const http = new Http(options);

export const items = () => http.get('/items');
export const add = () => http.post('/items', {});
export const tagged = () => http.tagged('/items');
export const counted = () => http.counted('/items');

// The client's own method is replaced.
class Patched {
  private inner = axios.create({ baseURL: '/api' });
  fetchAll(url: string) { return this.inner.get(url); }
}
export const patched = new Patched();
export const patch = () => patched.fetchAll('/items');
patched.fetchAll = (url: string) => axios.get('/v2' + url);

// A field that holds such an object.
export class Items {
  private http = http;
  one(id: string) { return this.http.get(`/items/${id}`); }
}
export const holder = new Items();

const shared = { baseURL: '/api' };
// Options a call spreads.
export class Spread {
  private client = axios.create();
  list() { return this.client.get('/items', { ...shared, timeout: 5 }); }
}
export const spread = new Spread();
