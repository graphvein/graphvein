// The executable helper reading (T093): a live export its own module
// reassigns.
import { live } from './exec';
export function useLive() { return fetch(live('/t087/items')); }
