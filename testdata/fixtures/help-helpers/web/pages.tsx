import { get, load, idle, save, version, again } from './http';
import useQuery from './useQuery';
import { Field } from './Field';
export function Page({ id }: { id: string }) {
  get({ url: '/users' });
  get({ url: `/users/${id}`, params: {} });
  load('/reports');
  idle('logo');
  useQuery({ path: '/users' });
  save('/settings/name', { method: 'POST', body: '' });
  version('/api/v1')('/users'); again('/users');
  return <Field apiPath="/settings/name" label="Name" />;
}
