"use server";

import { z } from "zod";
import { getUser, requireUser, validatedAction } from "@/lib/session";
import { store } from "@/lib/store";

export async function throwing(formData: FormData) {
  const user = await getUser();
  if (!user) {
    throw new Error("Not signed in");
  }
  await store.createOrder(user, String(formData.get("note")));
}

export async function returning(formData: FormData) {
  const user = await getUser();
  if (!user) {
    return { error: "Sign in first" };
  }
  await store.createOrder(user, String(formData.get("note")));
  return { ok: true };
}

export async function redirecting() {
  const user = await requireUser();
  await store.createOrder(user, "again");
}

export const wrapped = validatedAction(z.object({ note: z.string() }), async (data, user) => {
  await store.createOrder(user, data.note);
});
