import axios from 'axios';

export const install = () => {
  const id = axios.interceptors.request.use((config) => {
    try {
      const base = new URL(config.baseURL ?? '.', 'http://localhost/');
      const url = new URL(config.url ?? '', base);
      if (!url.pathname.includes('/api/')) return config;
      for (const [name, value] of Object.entries({ 'x-trace': '1' })) {
        if (!config.headers.has(name)) config.headers.set(name, value);
      }
    } catch {
      // Tracing never changes whether a request is sent.
    }
    return config;
  });
  return () => axios.interceptors.request.eject(id);
};

install();
