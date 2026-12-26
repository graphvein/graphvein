import { compacted, entityUrl, segments } from './address.js';

export const relative = () => fetch('api/items');
export const dotted = () => fetch('./api/items');
export const climbing = () => fetch('../api/items');
export const relativeParam = (id) => fetch(`api/items/${id}?full=1`).then((r) => r.json());
export const self = () => fetch('?page=2');
export const defined = () => fetch(API_PREFIX + '/items');
export const definedEmpty = () => fetch(`${EMPTY_HOST}/api/items`);
export const definedTwice = () => fetch(`${SPLIT_PREFIX}/docker/a/info`);
export const definedByVariable = () => fetch(`${READ_PREFIX}/docker/a/info`);
export const joined = (id) => fetch(entityUrl('/api/items', id)).then((r) => r.json());
export const joinedTwo = (id, part) => fetch(segments('items', id, 'parts', part)).then((r) => r.json());
export const joinedUnread = (id) => fetch(compacted('/api/items', id)).then((r) => r.json());
