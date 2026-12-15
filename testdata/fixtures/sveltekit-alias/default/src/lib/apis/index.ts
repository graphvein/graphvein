import { WEBUI_API_BASE_URL } from '$lib/constants';

export const getUsers = async (token: string) => {
	const res = await fetch(`${WEBUI_API_BASE_URL}/users/`, {
		method: 'GET',
		headers: { authorization: `Bearer ${token}` }
	});
	return res.json();
};
