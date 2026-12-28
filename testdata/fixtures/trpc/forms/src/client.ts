import { createTRPCClient, httpBatchLink, routerType } from "@trpc/client";

import { createTRPCClient as passedOn } from "./package";
import type { AppRouter, LoadedRouter, LooseRouter, PickedRouter } from "./root";
import type { createAppRouter } from "./root";

const links = [httpBatchLink({ url: "http://localhost/trpc" })];
// The three ways to name the router (TR-C1).
const typed = createTRPCClient<AppRouter>({ links });
const handed = createTRPCClient({ router: routerType<AppRouter>(), links });
const inline = createTRPCClient<ReturnType<typeof createAppRouter>>({ links });
// The function comes through a module that exports the package again (TR-C1).
const again = passedOn<AppRouter>({ links });
const loaded = createTRPCClient<LoadedRouter>({ links });
const loose = createTRPCClient<LooseRouter>({ links });
const picked = createTRPCClient<PickedRouter>({ links });

export async function throughTypes() {
  await typed.settings.get.query();
  await typed.admin.mutate();
  await typed.step.query();
  await typed.open.query();
  await typed.widgets.clock.now.query();
  await typed.widgets.list.query();
}
export async function throughValue() {
  await handed.whoami.query();
}
export async function throughInline() {
  await inline.whoami.query();
}
export async function throughModule() {
  await again.whoami.query();
}
export async function throughPromise() {
  await loaded.later.query();
}
export async function notRead() {
  await loose.fine.query();
  // Status server_unproven.
  await loose.unsure.query();
  await loose.changed.query();
  await loose.replaced.query();
}
export async function notNamed() {
  // Status client_unproven.
  await picked.item.query();
}
