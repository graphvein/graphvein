"use server";

import { save } from "../store";

// Which pages show the action is not read, so the middleware may stand in front.
export async function rename(formData: FormData) {
  await save(String(formData.get("name")));
}
