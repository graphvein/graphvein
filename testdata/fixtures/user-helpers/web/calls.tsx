import { useQueryApi, call, useOpen, rewriting, other } from './api';
import usePages from './usePages';
import { Field, Switch, Plain, Kept } from './Field';
declare const extra: { path: string };
declare const someUrl: string;
declare const someMethod: string;
const ITEMS = '/items';
const FIRST = { path: '/items' };
const shared = { path: '/items', params: { all: true } };
export function List({ id, base }: { id: string; base: string }) {
  useQueryApi({ path: '/items' });
  useQueryApi({ path: `${ITEMS}/${id}`, params: {} });
  useQueryApi({ path: 'items?all=1' });
  useQueryApi({ ...FIRST, params: {} });
  useQueryApi(shared);
  useQueryApi({ path: '/items', ...extra });
  useQueryApi({ path: someUrl });
  useQueryApi({ path: `${base}/items` });
  useQueryApi({ path: 'https://t163.example.com/items' });
  useQueryApi({ path: '/t163/api/items' });
  useQueryApi({ path: '' });
  useQueryApi({} as any);
  call({ url: '/items' });
  call({ url: '/items', method: 'POST' });
  call({ method: 'delete', url: `/items/${id}` });
  call({ method: someMethod, url: '/items' });
  usePages('/pages', { all: 1 });
  usePages(id ? '/pages' : '/items');
  useOpen('/t163/open/status');
  rewriting({ path: '/items' });
  other({ address: '/items' });
  return (
    <>
      <Field apiPath="/settings/name" label="Name" />
      <Field label="Nowhere" />
      <Field apiPath="" label="Empty" />
      <Field label="Spread" {...extra} />
      <Switch to="/settings/open" verb="PUT" />
      <Switch to={'/settings/name'} />
      <Plain />
      <Kept to="/settings/open" />
    </>
  );
}
export const items = { all: () => call({ url: '/items' }) };
export function one(id: string) {
  return call({ url: `/items/${id}` });
}
export const first = () => one('first');
