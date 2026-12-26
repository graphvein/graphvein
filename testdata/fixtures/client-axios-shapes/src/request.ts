import axios from 'axios';

async function _get(url: string) {
  const response = await axios.get(url);
  return response.data;
}

async function _post(url: string, data?: unknown) {
  const response = await axios.post(url, data);
  return response.data;
}

const setHeader = (config: { headers?: Record<string, string> }, token: string) => {
  const headers = (config.headers ?? {}) as Record<string, string>;
  headers['Authorization'] = `Bearer ${token}`;
  config.headers = headers;
};

axios.defaults.withXSRFToken = false;
axios.defaults.headers.common['Accept-Language'] = 'en';

axios.interceptors.request.use(async (config) => {
  const token = await Promise.resolve(config.url ? 'token' : '');
  if (token) {
    setHeader(config, token);
  }
  (config as { attempt?: number }).attempt ??= 1;
  return config;
});

axios.interceptors.response.use(
  (response) => response,
  async (error) => Promise.reject(error),
);

export default {
  get: _get,
  post: _post,
};
