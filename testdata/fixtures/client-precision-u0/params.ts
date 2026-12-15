import { API_BASE } from './params-base';

const searchByPath = async (path: string, token: string, name: string) => {
	const query = new URLSearchParams({ name });
	const res = await fetch(`${API_BASE}/files/${path}?${query}`, {
		headers: { Accept: 'application/json', authorization: `Bearer ${token}` }
	});
	return res;
};
export const searchFiles = (token: string, name = '*') => searchByPath('search', token, name);
export const searchUserFiles = (token: string, name = '*') => searchByPath('user/search', token, name);

const countByPath = async (path: string, token: string) => {
	const res = await fetch(`${API_BASE}/files/${path}`, {
		headers: { Accept: 'application/json', authorization: `Bearer ${token}` }
	});
	return res;
};
export const fileCount = (token = '') => countByPath('count', token);
export const userFileCount = (token = '') => countByPath('user/count', token);

const metaById = (id: string) => fetch(`${API_BASE}/files/${id}/meta`);
export const fileMeta = (id: string) => metaById(id);
export const fixedMeta = () => metaById('abc');

const metaByPath = (path: string) => fetch(`${API_BASE}/files/${path}/meta`);
export const nestedMeta = () => metaByPath('a/b');
