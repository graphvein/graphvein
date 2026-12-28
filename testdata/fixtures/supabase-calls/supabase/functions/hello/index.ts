import { createClient } from "jsr:@supabase/supabase-js@2";
import { reply } from "../_shared/client.ts";

const supabase = createClient(Deno.env.get("SUPABASE_URL")!, Deno.env.get("SUPABASE_ANON_KEY")!);

async function handler(_req: Request): Promise<Response> {
  const { data } = await supabase.rpc("add", { a: 1, b: 2 });
  return reply(data);
}

Deno.serve(handler);
