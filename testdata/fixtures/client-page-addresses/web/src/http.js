import axios from 'axios';
import { withVersion } from './version.js';

const queries = axios.create({ baseURL: '/api' });
queries.interceptors.request.use((config) => {
  config.params = { ...config.params, tenant: 1 };
  config.url += config.url.includes('?') ? '&t=1' : '?t=1';
  return config;
});
export const addsQuery = () => queries.get('/items');

const defaulted = axios.create();
defaulted.interceptors.request.use((config) => {
  config.baseURL = config.baseURL || '/api';
  return config;
});
export const defaultBase = () => defaulted.get('/items');
export const ownBase = () => defaulted.get('/items', { baseURL: '/v2' });

const versioned = axios.create();
versioned.interceptors.request.use(withVersion);
export const notMatched = () => versioned.get('/api/items');
export const matched = (id) => versioned.get(`/api/docker/${id}/info`).then((r) => r.data);

const PREFIX = '/api';
const prefixed = axios.create();
prefixed.interceptors.request.use((config) => {
  if (config.url.startsWith('/v2')) return config;
  config.url = `${PREFIX}${config.url}`;
  return config;
});
export const prefix = () => prefixed.get('/items');
export const noPrefix = () => prefixed.get('/v2/items');

const USE_MOCK = import.meta.env.VITE_USE_MOCK === 'true';
const mockable = axios.create();
export async function setupMock(adapter) {
  if (!USE_MOCK) {
    return;
  }
  mockable.defaults.adapter = adapter;
}
export const mocked = () => mockable.get('/api/items');

const waiting = [];
const queued = axios.create();
queued.interceptors.request.use((config) => {
  if (waiting.length > 0) {
    return new Promise((resolve) => {
      waiting.push((token) => {
        config.headers.Authorization = token;
        resolve(config);
      });
    });
  }
  return config;
});
export const promised = () => queued.get('/api/items');

const signed = axios.create();
signed.interceptors.request.use((config) => {
  config.url = config.url.replace('items', 'orders');
  return config;
});
export const rewritten = () => signed.get('/api/items');

const hosted = axios.create();
export const setupHost = () => {
  hosted.interceptors.request.use((config) => {
    config.url = `${EMPTY_HOST}${config.url}`;
    return config;
  });
};
export const emptyPrefix = () => hosted.get('/api/items');

const guarded = axios.create();
export const forTests = () => {
  guarded.interceptors.request.use((config) => {
    throw new Error(`not mocked: ${config.url}`);
  });
};
export const onlyThrows = () => guarded.get('/api/items');
