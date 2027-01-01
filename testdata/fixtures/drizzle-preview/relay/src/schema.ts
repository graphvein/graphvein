import { sql } from "drizzle-orm";
import {
  bigint, bigserial, boolean, check, char, date, doublePrecision, foreignKey, index, integer, json, jsonb, numeric, pgEnum, pgTable, primaryKey, real, serial, smallint, text, time,
  timestamp, unique, uniqueIndex, uuid, varchar,
} from "drizzle-orm/pg-core";

export const mood = pgEnum("mood", ["calm", "loud"]);
export const users = pgTable(
  "users",
  {
    id: serial("id").primaryKey(),
    userId: varchar("user_id", { length: 255 }).notNull().unique(),
    handle: varchar("handle", { length: 40 }).unique("users_handle_key"),
    email: text().notNull(),
    fullName: text("full_name").default("nobody"),
    age: integer().default(7),
    active: boolean("active").notNull().default(true),
    score: doublePrecision("score"),
    ratio: real(),
    price: numeric("price", { precision: 10, scale: 2 }),
    big: bigint("big", { mode: "number" }).notNull(),
    small: smallint("small"),
    code: char("code", { length: 3 }),
    ref: uuid("ref").defaultRandom(),
    data: jsonb("data").notNull(),
    raw: json("raw"),
    feeling: mood("feeling").default("calm"),
    tags: text("tags").array(),
    born: date("born"),
    wakes: time("wakes"),
    seenAt: timestamp("seen_at", { withTimezone: true }).defaultNow(),
    made: timestamp("made", { mode: "string" }).notNull(),
    twice: integer("twice").generatedAlwaysAs(sql`1 + 1`),
  },
  (t) => [
    index("users_name_idx").on(t.fullName),
    index().on(t.email),
    uniqueIndex("users_email_idx").on(t.email, t.active),
    check("users_age", sql`${t.age} > 0`),
  ],
);
export const devices = pgTable(
  "devices",
  {
    userId: varchar("user_id", { length: 255 }).notNull().references(() => users.userId, { onDelete: "cascade" }),
    deviceId: varchar("device_id", { length: 255 }).notNull(),
    owner: integer("owner").references(() => users.id),
    seq: bigserial("seq", { mode: "number" }),
    kind: integer("kind"),
  },
  (t) => [primaryKey({ columns: [t.userId, t.deviceId] }), unique("devices_seq").on(t.seq), unique().on(t.kind, t.owner)],
);
export const events = pgTable(
  "events",
  { id: uuid("id").primaryKey(), user: varchar("user", { length: 255 }), device: varchar("device", { length: 255 }) },
  (t) => [foreignKey({ columns: [t.user, t.device], foreignColumns: [devices.userId, devices.deviceId], name: "events_device" })],
);
