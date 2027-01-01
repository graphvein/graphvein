import { PrismaClient } from "@prisma/client";

const prisma = new PrismaClient();

export async function writeLog(): Promise<void> {
  await prisma.log.create({ data: { id: 1 } });
}

export async function writeMovie(): Promise<void> {
  await prisma.movie.create({ data: { id: 1 } });
}

export async function report(): Promise<void> {
  await fetch("http://report.example.com/v1");
}
