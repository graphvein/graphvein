import { ITEMS } from '$api';
import { LIB } from '$lib';

export const load = async () => {
	await fetch(ITEMS);
	await fetch(LIB);
};
