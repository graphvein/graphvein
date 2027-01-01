// FN-I5: types alone load nothing.
import type { Knex } from "knex";
import { type Job, type Queue } from "bullmq";
export type { Knex } from "knex";

export type Both = Knex | Job | Queue;
