import { PASSED, WRITTEN } from './endpoint-table';

declare function register(table: object): void;

register(PASSED);
WRITTEN.BY_ID = (id: string) => `/api/other/${id}`;
