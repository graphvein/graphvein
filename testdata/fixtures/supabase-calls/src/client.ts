import { createClient } from "@supabase/supabase-js";

export const supabase = createClient("https://fixture.supabase.co", "anon");
export const apiClient = createClient("https://fixture.supabase.co", "anon", { db: { schema: "api" } });
export const AVATARS = "avatars";
