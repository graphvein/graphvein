// FN-I4: the driver belongs to Drizzle here.
import { drizzle } from "drizzle-orm/node-postgres";
import { Pool } from "pg";

export const db = drizzle(new Pool());
