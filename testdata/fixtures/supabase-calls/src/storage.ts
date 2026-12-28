import type { SupabaseClient } from "@supabase/supabase-js";
import { AVATARS, supabase } from "./client";

export async function upload(file: File) {
  return supabase.storage.from(AVATARS).upload("a.png", file);
}

export async function remove() {
  const bucket = "documents";
  await supabase.storage.from(bucket).remove(["a.pdf"]);
  return supabase.storage.from(bucket).list();
}

export function url() {
  return supabase.storage.from("avatars").getPublicUrl("a.png");
}

export async function configured() {
  return supabase.storage.from("exports").createSignedUrl("a.csv", 60);
}

export async function constBucket(file: File) {
  const documents = supabase.storage.from("documents");
  await documents.upload("a.pdf", file);
  return documents.download("a.pdf");
}

export async function deleted() {
  return supabase.storage.from("temporary").list();
}

export async function cache() {
  return supabase.storage.from("avatars").purgeCache("a.png");
}

export function handedOn() {
  return supabase.storage.from("avatars");
}

export async function anyBucket(name: string) {
  return supabase.storage.from(name).list();
}

export async function parameter(client: SupabaseClient) {
  return client.storage.from("avatars").list();
}

export async function copyWithin() {
  return supabase.storage.from("documents").copy("a.pdf", "b.pdf");
}

export async function copyToOther() {
  return supabase.storage.from("documents").copy("a.pdf", "b.pdf", { destinationBucket: "avatars" });
}

export async function moveToOther() {
  return supabase.storage.from("documents").move("a.pdf", "b.pdf", { destinationBucket: AVATARS });
}

export async function copyToUndeclared() {
  return supabase.storage.from("documents").copy("a.pdf", "b.pdf", { destinationBucket: "archive" });
}

export async function copyToAny(bucket: string) {
  return supabase.storage.from("documents").copy("a.pdf", "b.pdf", { destinationBucket: bucket });
}
