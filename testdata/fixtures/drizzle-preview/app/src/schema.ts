import { integer, primaryKey, real, sqliteTable, text, uniqueIndex, blob } from "drizzle-orm/sqlite-core";

export const notes = sqliteTable(
  "notes",
  {
    id: integer("id").primaryKey({ autoIncrement: true }),
    title: text("title").notNull().unique(),
    bodyText: text(),
    done: integer({ mode: "boolean" }).notNull().default(false),
    weight: real("weight"),
    image: blob("image"),
  },
  (t) => [uniqueIndex("notes_title_done").on(t.title, t.done)],
);
export const links = sqliteTable(
  "links",
  { from: integer("from_id").notNull().references(() => notes.id, { onDelete: "cascade" }), to: integer("to_id").notNull() },
  (t) => [primaryKey({ columns: [t.from, t.to] })],
);
