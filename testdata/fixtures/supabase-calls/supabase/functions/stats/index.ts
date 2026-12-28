import { createClient } from "https://esm.sh/@supabase/supabase-js@2.45.0";
import { reply } from "../_shared/client.ts";

const supabase = createClient(Deno.env.get("SUPABASE_URL")!, Deno.env.get("SUPABASE_ANON_KEY")!);

function warmUp() {}
function audit(next: () => Promise<Response>) {
  return next();
}
function neverRun() {}

// Stored, and used by nothing: what it calls may never run.
export const routes = { "/old": () => neverRun() };

(() => {
  warmUp();
})();

Deno.serve(async () => {
  return audit(async () => {
    const { data } = await supabase.rpc("list_notes", { owner: "00000000-0000-0000-0000-000000000000" });
    return reply(data);
  });
});
