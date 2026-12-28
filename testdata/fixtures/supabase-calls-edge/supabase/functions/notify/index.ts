import { createClient } from "npm:@supabase/supabase-js@2";

const supabase = createClient(Deno.env.get("SUPABASE_URL")!, Deno.env.get("SUPABASE_ANON_KEY")!);

async function latest() {
  const { data } = await supabase.from("notes").select("body").limit(1);
  return data;
}

Deno.serve(async () => {
  const { data } = await supabase.rpc("count_notes");
  return new Response(JSON.stringify({ count: data, latest: await latest() }));
});
