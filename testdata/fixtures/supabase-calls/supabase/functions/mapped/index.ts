import { createClient } from "supabase";

const supabase = createClient(Deno.env.get("SUPABASE_URL")!, Deno.env.get("SUPABASE_ANON_KEY")!);

Deno.serve(async () => {
  await supabase.functions.invoke("hello");
  return new Response("ok");
});
