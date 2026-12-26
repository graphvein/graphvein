import { memo, useEffect } from 'react'; import { NAME } from './constants';
import { Boxed, Field, Hoisted, Slider, useItems, useLoad, useNumbered, usePages, usePagesByName } from './fields';

const text = (data: unknown) => <p>{JSON.stringify(data)}</p>;

export const Loaded = () => text(useLoad('/api/orders'));
export const Listed = () => text(useItems('/items').data);
export const Middleware = () => text(useItems('/items', { use: [(next: any) => (_key: any, f: any, c: any) => next('/v2/items', f, c)] }).data);
export const Paged = () => text(usePages('/api/items', 'sort=name').data);
export const PagedByName = () => text(usePagesByName('/api/orders').data);
export const Numbered = () => text(useNumbered('/api/items').data);
export const Fields = () => <Field path="/admin/config/title" label="Title" submit />;
export const SpreadField = () => <Field {...NAME} submit />;
export const Silent = () => <Field path="/admin/config/nsfw" />;
export const Rest = (props: { path: string }) => <Field {...props} submit />;
export const Given = () => <Rest path="/orders" />;
export const Slides = () => <Slider url="/api/items" title="Items" />;
export const Changed = ({ given = { path: '/orders' } }: { given?: { path: string } }) => <Field path="/items" submit {...given} />;
export const Childless = () => <Boxed path="/items" />;
export const WithChildren = () => <Boxed path="/items">text</Boxed>;
export const WithClass = () => <Boxed path="/items" className="wide" />;
export const HoistedPage = () => <Hoisted url="/api/items" hidden />;
export const CommentSpread = ({ given = { path: '/orders' } }: { given?: { path: string } }) => <Boxed path="/items" {/* later */ ...given} />;

// HP-U: another function calls the component with other attributes.
const withV2 = (C: any) => (p: any) => <C {...p} url={`/v2${p.url}`} />;
const Wrapped = withV2(function Wrapped({ url }: { url: string }) {
  useEffect(() => { void fetch(url); }, [url]);
  return <i />;
});
// HP-3: memo shows the component as it is.
const Kept = memo(function Kept({ url }: { url: string }) {
  useEffect(() => { void fetch(url); }, [url]);
  return <i />;
});
export const WrappedPage = () => <Wrapped url="/items" />;
export const KeptPage = () => <Kept url="/api/items" />;
