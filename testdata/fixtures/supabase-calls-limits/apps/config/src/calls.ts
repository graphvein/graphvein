import { createClient } from "@supabase/supabase-js";

const supabase = createClient("https://limits.supabase.co", "anon");

export async function moved() {
  return supabase.functions.invoke("moved");
}

export async function hello() {
  return supabase.functions.invoke("hello");
}
