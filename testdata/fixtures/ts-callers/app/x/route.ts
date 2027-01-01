import { helper, log } from "../../src/chain-helpers";

function withAuth<T>(handler: T): T {
  log();
  return handler;
}

// The wrapped function belongs to the route, the wrapper to the constant.
export const GET = withAuth(async () => {
  helper();
  return new Response("ok");
});

export async function POST(): Promise<Response> {
  helper(); // POST has a record of its own
  return new Response("ok");
}
