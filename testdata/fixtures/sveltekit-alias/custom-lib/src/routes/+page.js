import { API } from '$lib/constants';

export const load = async () => fetch(`${API}/shared/ping`);
