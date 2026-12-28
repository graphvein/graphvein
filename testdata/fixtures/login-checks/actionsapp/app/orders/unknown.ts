"use server";

import { getUser } from "@/lib/session";
import { store } from "@/lib/store";
import { track } from "company-tracking";

// The answer comes after data was read.
export async function late() {
  const all = await store.findOrders();
  const user = await getUser();
  if (!user) {
    throw new Error("Not signed in");
  }
  return all;
}

// The same with an answer instead of an error.
export async function answered() {
  const all = await store.findOrders();
  const user = await getUser();
  if (!user) {
    return { error: "Sign in first", count: all.length };
  }
  await store.createOrder(user, "counted");
  return { ok: true };
}

// Without a user it fails on user.length: nobody wrote that it should.
export async function broken() {
  const user = await getUser();
  await store.createOrder("visitor", `for ${(user as string).length}`);
}

// The login goes to code that is not read.
export async function handed() {
  const user = await getUser();
  await track(user);
  await store.createOrder("visitor", "tracked");
}
