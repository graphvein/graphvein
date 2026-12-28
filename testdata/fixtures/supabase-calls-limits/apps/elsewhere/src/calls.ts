import { createClient } from "@supabase/supabase-js";

const supabase = createClient("https://limits.supabase.co", "anon");

export async function rpc() {
  return supabase.rpc("todo_count");
}

export async function invoke() {
  return supabase.functions.invoke("hello");
}
