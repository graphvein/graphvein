import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { z } from "zod";

const users: Record<string, string> = { "session-ana": "ana" };

export async function getUser() {
  const session = (await cookies()).get("session");
  if (!session?.value) {
    return null;
  }
  return users[session.value] ?? null;
}

export async function requireUser() {
  const user = await getUser();
  if (!user) {
    redirect("/login");
  }
  return user;
}

// A wrapper that checks the input and then the login.
export function validatedAction(schema: z.ZodType<any>, action: (data: any, user: string) => Promise<any>) {
  return async (formData: FormData) => {
    const result = schema.safeParse(Object.fromEntries(formData));
    if (!result.success) {
      return { error: "The input is not complete" };
    }
    const user = await getUser();
    if (!user) {
      throw new Error("Not signed in");
    }
    return action(result.data, user);
  };
}
