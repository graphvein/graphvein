import { createHashRouter, type RouteObject } from 'react-router';

// RR6: the routes are a parameter behind a local variable.
export function makeRouter(routes: RouteObject[]) {
  const root = { path: '/', children: routes };
  return createHashRouter([root]);
}

// RR6: a route whose children are built by a call.
export const settingsRouter = createHashRouter([
  { path: 'settings', children: ['a', 'b'].map((path) => ({ path })) },
]);

// RR1: the children are a constant of the file.
const helpRoutes: RouteObject[] = [{ path: 'faq' }];
export const helpRouter = createHashRouter([{ path: 'help', children: helpRoutes }]);
