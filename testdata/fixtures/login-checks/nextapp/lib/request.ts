import { unauthorized } from "@/lib/response";

function bearer(request: Request) {
  const header = request.headers.get("authorization");
  return header?.split(" ")[1];
}

async function checkAuth(request: Request) {
  const token = bearer(request);
  if (!token) {
    return null;
  }
  return { token };
}

export async function parseRequest(request: Request, schema?: any, options?: { skipAuth: boolean }) {
  let error: undefined | (() => Response);
  let auth = null;
  const url = new URL(request.url);
  const query = Object.fromEntries(url.searchParams);

  if (schema) {
    const result = schema.safeParse(query);
    if (!result.success) {
      error = () => Response.json({}, { status: 400 });
    }
  }
  if (!options?.skipAuth && !error) {
    auth = await checkAuth(request);
    if (!auth) {
      error = () => unauthorized();
    }
  }
  return { query, auth, error };
}
