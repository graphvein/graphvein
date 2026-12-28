import { cookies } from "next/headers";
import { jwtVerify } from "jose";

// The name says nothing about a login.
export async function getServerProfile() {
  const jar = await cookies();
  const session = jar.get("session")?.value;
  if (!session) {
    throw new Error("nobody");
  }
  return jwtVerify(session, new Uint8Array());
}

export async function loadItems() {
  return list();
}

async function list() {
  return [1, 2];
}
