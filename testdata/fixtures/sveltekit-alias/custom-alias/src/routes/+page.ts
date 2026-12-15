import { ITEMS } from '$api';
import { TAGS } from '$utils/paths';
import { ORDERS } from '$settings';
import { BOTH } from '$both';
import { STAR } from '$both/deep';
import { LIB } from '$lib';

export const load = async () => {
	await fetch(ITEMS);
	await fetch(TAGS);
	await fetch(ORDERS);
	await fetch(BOTH);
	await fetch(STAR);
	await fetch(LIB);
};
