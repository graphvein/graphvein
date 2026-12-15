import axios from 'axios';

// Browser code: today's rules, unchanged (no server-side evidence).
export function listOrders() {
  return axios.get('/orders');
}
