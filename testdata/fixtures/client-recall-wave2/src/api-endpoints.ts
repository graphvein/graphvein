let BASE_URL = '';
if (typeof process === 'undefined' || (process as { browser?: boolean }).browser === true) {
  const baseEl = document.querySelector('base');
  BASE_URL = baseEl?.getAttribute('href') || '/';
}

if (BASE_URL && BASE_URL.endsWith('/')) {
  BASE_URL = BASE_URL.slice(0, -1);
}

export const apiBaseUrl = () => BASE_URL;
export const user = () => `${BASE_URL}/api/user`;
export const agent = (id: string) => `${apiBaseUrl()}/api/agents/${encodeURIComponent(id)}`;
export const files = () => `${BASE_URL}/api/files`;
export const fileTrash = () => `${files()}/trash`;
export const trashedFile = (id: string) => `${fileTrash()}/${encodeURIComponent(id)}`;
export const restoreFile = (id: string) => `${trashedFile(id)}/restore`;
export const plain = () => '/api/plain';
export const misplaced = () => '/api' + BASE_URL + '/plain';
export const bare = () => BASE_URL;
