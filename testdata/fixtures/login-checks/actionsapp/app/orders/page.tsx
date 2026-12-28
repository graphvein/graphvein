import { requireUser } from "@/lib/session";
import { store } from "@/lib/store";
import { open, optional, whoami } from "./none";
import { redirecting, returning, throwing, wrapped } from "./seen";

export default function Page() {
  async function seenInline() {
    "use server";
    const user = await requireUser();
    await store.createOrder(user, "inline");
  }
  async function noneInline() {
    "use server";
    await store.createOrder("visitor", "inline");
  }
  const actions = { throwing, returning, redirecting, wrapped, open, optional, whoami, seenInline, noneInline };
  return (
    <main>
      {Object.entries(actions).map(([name, action]) => (
        <form key={name} id={name} action={action as (data: FormData) => Promise<void>}>
          <input name="note" defaultValue="hello" />
        </form>
      ))}
    </main>
  );
}
