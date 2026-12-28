import { createClient } from "@supabase/supabase-js";

const supabase = createClient("https://fixture.supabase.co", "anon");

// The package has no Supabase project of its own: the one above it answers.
export async function load() {
  const { data } = await supabase.functions.invoke("hello");
  await supabase.storage.from("avatars").list();
  return supabase.rpc("add", { a: Number(data), b: 1 });
}
