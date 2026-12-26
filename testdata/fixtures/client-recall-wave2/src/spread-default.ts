import { _get2 } from './shaped';

const extra = { ping: () => 1 };
export default { ...extra, get: _get2 };
