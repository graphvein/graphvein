// FN-I1: queries of its own through the driver; and tables of TypeORM.
import { Pool } from "pg";
import { DataSource } from "typeorm";

export const pool = new Pool();
export const source = DataSource;
export const orders = (from: DataSource) => from.createQueryBuilder().select();
