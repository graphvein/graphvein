import type { Shape } from './shapes';
import { label } from './shared';

// Loaded only by the route file clients.ts (a value import): side
// import_graph, placed by SI-2 and linked to users' GET /users/{id}.
export async function report(id: string): Promise<Shape> {
  const res = await fetch(`${process.env.USERS_URL}/users/report`);
  void id;
  return { name: label(await res.text()) };
}
