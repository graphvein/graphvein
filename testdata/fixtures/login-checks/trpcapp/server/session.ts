const sessions: Record<string, { id: string; role: string }> = { "token-ana": { id: "ana", role: "member" } };

// Without a valid token there is no user.
export async function getSession(headers: Headers) {
  const token = headers.get("authorization")?.replace("Bearer ", "");
  if (!token) {
    return { session: null, user: null };
  }
  const user = sessions[token];
  if (!user) {
    return { session: null, user: null };
  }
  return { session: { user }, user };
}
