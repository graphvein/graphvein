let BASE_URL = '';
if (typeof process === 'undefined' || (process as { browser?: boolean }).browser === true) {
  const baseEl = document.querySelector('base');
  BASE_URL = baseEl?.getAttribute('href') || '/';
}

if (BASE_URL && BASE_URL.endsWith('/')) {
  BASE_URL = BASE_URL.slice(0, -1);
}

export const user = () => `${BASE_URL}/api/user`;
export const me = () => `${BASE_URL}/api/me`;
