import axios from 'axios';

let token = '';

const createApi = () => {
  const api = axios.create({ baseURL: '/svc' });
  api.interceptors.request.use(
    async (config) => {
      if (token) {
        config.headers = config.headers ?? {};
        config.headers.Authorization = `Bearer ${token}`;
      }
      return config;
    },
    (error) => {
      return Promise.reject(error);
    },
  );
  return api;
};

export const setToken = (value: string) => {
  token = value;
};

export const api = createApi();
