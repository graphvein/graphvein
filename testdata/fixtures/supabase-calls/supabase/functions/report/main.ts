import { serve } from "https://deno.land/std@0.168.0/http/server.ts";
import { admin, reply } from "../_shared/client.ts";

async function build(): Promise<string> {
  const { data } = await admin.storage.from("exports").download("report.csv");
  return data ? await data.text() : "";
}

serve(async () => reply(await build()));
