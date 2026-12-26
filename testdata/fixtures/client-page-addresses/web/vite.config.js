import { defineConfig } from 'vite';

export default defineConfig({
  define: {
    API_PREFIX: JSON.stringify('/api'),
    EMPTY_HOST: '""',
    SPLIT_PREFIX: '"/api"',
    READ_PREFIX: JSON.stringify(process.env.READ_PREFIX || '/api'),
  },
});
