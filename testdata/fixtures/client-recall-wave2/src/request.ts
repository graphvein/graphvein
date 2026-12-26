import axios from 'axios';

async function _get(url: string, options?: object) {
  const response = await axios.get(url, { ...options });
  return response.data;
}

async function _post(url: string, data?: unknown) {
  const response = await axios.post(url, JSON.stringify(data));
  return response.data;
}

const setHeader = (config: { headers?: Record<string, string> }, token: string) => {
  const headers = config.headers ?? {};
  headers['Authorization'] = `Bearer ${token}`;
  config.headers = headers;
};

axios.interceptors.request.use(async (config) => {
  setHeader(config, 'token');
  (config as { attempt?: number }).attempt ??= 1;
  return config;
});

export default {
  get: _get,
  post: _post,
};
