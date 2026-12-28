import { createCaller, appRouter } from "./root";
import { createCallerFactory } from "./trpc";

// Server-side callers call by path, whatever the type (TR-C4).
export async function nightly() {
  const caller = createCaller({ user: "cron" });
  await caller.post.create({ title: "x" });
  await caller.article.all();
  return caller.ping();
}

export async function direct() {
  await appRouter.createCaller({ user: "cron" }).user.me();
  const inline = createCallerFactory(appRouter)(async () => ({ user: null }));
  return inline.slow.run();
}

// A caller among the results of a function (TR-C9).
async function prepare(user: string) {
  const caller = appRouter.createCaller({ user });
  return { user, caller, second: createCaller({ user }) };
}

const prepareCron = () => prepare("cron");

export async function prepared() {
  const { user, caller, second: other } = await prepareCron();
  await caller.article.byId({ id: user });
  return other.ping();
}

// A router taken from an awaited import (TR-C4).
export async function loaded() {
  const { postRouter } = await import("./routers/post");
  return postRouter.createCaller({ user: "cron" }).count();
}
