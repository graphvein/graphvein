import { NAME, TITLE } from './constants'; import { kept } from './kept';
import { bound } from './bound';
import * as refused from './refused';
import { ask, authed, load, maybe, read, save, send } from './request';

// Every call of the fixture by name, for TestHandedPathOracle.
export const calls: Record<string, () => unknown> = { ...kept, ...bound,
  posted: () => send({ path: '/items' }),
  put: () => send({ path: '/items', method: 'PUT' }),
  member: () => read({ url: '/api/items' }),
  constant: () => load({ url: `/api/items/${7}`, id: '7' }),
  taken: () => {
    const { path } = NAME;
    return send({ path });
  },
  spreadConstant: () => send({ ...NAME }),
  asked: () => ask({ to: '/api/items/7', method: 'delete' }),
  askedPlainly: () => ask({ to: '/api/items' }),
  prefixed: () => authed('/items'),
  whole: () => authed('http://app.test/items'),
  saved: () => save({ path: TITLE }),
  submitted: () => maybe({ path: '/admin/config/nsfw', submit: true }),
  notSubmitted: () => maybe({ path: '/admin/config/nsfw' }),
  empty: () => maybe({ path: '', submit: true }),

  replaced: () => refused.replaced({ path: '/items' }),
  written: () => refused.written({ path: '/items' }),
  spreadLater: () => send({ path: '/items', ...refused.other() }),
  several: () => refused.several({ path: '/items' }),
  one: () => refused.one({ id: 'a7' }),
  found: () => refused.found({ text: 'a/b' }),
  based: () => refused.based('/items', refused.other()),
  unknown: () => send(refused.other() as never),
};
