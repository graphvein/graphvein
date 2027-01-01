"use server";
import { requireUser } from "@/lib/need";
import { db } from "@/lib/db";
export async function actn() { requireUser(); await db.user.deleteMany(); }
export async function acty() { await requireUser(); await db.user.deleteMany(); }
