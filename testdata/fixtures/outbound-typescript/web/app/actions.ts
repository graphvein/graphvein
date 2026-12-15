'use server';

// A 'use server' module runs on the server (side use_server); Compose sets
// USERS_URL for web (SI-2).
export async function loadUsers() {
  const res = await fetch(`${process.env.USERS_URL}/users`);
  return res.json();
}
