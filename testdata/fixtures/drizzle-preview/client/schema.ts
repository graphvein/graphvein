import { pgTable, text } from "drizzle-orm/pg-core";

// DR-K2: a name that casing would change is not claimed; a written one is.
export const guests = pgTable("guests", { id: text("id").primaryKey(), firstName: text(), lastName: text("last_name") });
