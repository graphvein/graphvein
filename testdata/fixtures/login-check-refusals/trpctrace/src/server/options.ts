const secureCookies = () => process.env.APP_URL?.startsWith("https://") || process.env.HOSTED === "1";

const cookieOptions = () => ({
  domain: process.env.COOKIE_DOMAIN ?? undefined,
  path: process.env.BASE_PATH || "/",
  secure: secureCookies(),
});

const cookieName = (name: string) =>
  [
    secureCookies() ? "__Secure-" : "",
    name,
    process.env.REGION ? `.${process.env.REGION}` : process.env.SUFFIX ? `.${process.env.SUFFIX}` : "",
  ].join("");

// Six names and options made of settings: they say nothing about the visitor.
export const getAuthOptions = () => ({
  cookies: {
    sessionToken: { name: cookieName("session"), options: cookieOptions() },
    csrfToken: { name: cookieName("csrf"), options: cookieOptions() },
    callbackUrl: { name: cookieName("callback"), options: cookieOptions() },
    state: { name: cookieName("state"), options: cookieOptions() },
    nonce: { name: cookieName("nonce"), options: cookieOptions() },
    verifier: { name: cookieName("verifier"), options: cookieOptions() },
  },
});
