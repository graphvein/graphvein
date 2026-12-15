import { getUsers } from '$lib/apis';

export const load = async () => ({ users: await getUsers('') });
