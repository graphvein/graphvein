"use server";

import { getUser } from "@/lib/session";
import { store } from "@/lib/store";

export async function open(formData: FormData) {
  await store.createOrder("visitor", String(formData.get("note")));
}

// It reads the login and works without one.
export async function optional(formData: FormData) {
  const user = await getUser();
  const id = await store.createOrder("visitor", String(formData.get("note")));
  return user ? `Order ${id} is in your list` : `Order ${id} is sent`;
}

// Nothing stands behind the login: it only says who is signed in.
export async function whoami() {
  const user = await getUser();
  if (!user) {
    return "visitor";
  }
  return user;
}
