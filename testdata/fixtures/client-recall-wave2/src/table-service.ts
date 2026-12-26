import axios from 'axios';
import { ITEMS, PASSED, WRITTEN, CONDITIONAL, WITH_METHOD } from './endpoint-table';

export const listTableItems = () => axios.get(ITEMS.BASE);
export const getItem = (id: string) => axios.get(ITEMS.BY_ID(id));
export const getItemHistory = (id: string) => axios.get(ITEMS.HISTORY(id));
export const deleteEntity = (id: string) => axios.delete(ITEMS.ENTITY(id, id));
export const getByKey = (key: string) => axios.get(ITEMS.BY_ID(key));
export const getPassed = (id: string) => axios.get(PASSED.BY_ID(id));
export const getWritten = (id: string) => axios.get(WRITTEN.BY_ID(id));
export const getConditional = (id: string) => axios.get(CONDITIONAL.BY_ID(id));
export const getWithMethod = (id: string) => axios.get(WITH_METHOD.BY_ID(id));
export const searchItems = () => getByKey('search');
