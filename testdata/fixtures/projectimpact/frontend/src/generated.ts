import { listUsers } from '../api/generated/default/default';
export function everyone() {
  return listUsers();
}
