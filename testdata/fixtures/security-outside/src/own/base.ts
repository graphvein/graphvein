declare const window: { env?: { BASE_URL?: string }; pageData: { baseURL: string } };

const ensureSlashes = (url: string) => {
  if (!url.startsWith("/")) {
    url = "/" + url;
  }
  if (url.endsWith("/")) {
    url = url.slice(0, -1);
  }
  return url;
};

// Empty, or a text that starts with a slash: a path of the page's own server.
export const ownBase = window.env?.BASE_URL ? ensureSlashes(window.env.BASE_URL) : "";

const trimmed = (url: string) => {
  if (url.endsWith("/")) {
    url = url.slice(0, -1);
  }
  return url;
};

// The setting may be the address of another server.
export const openBase = window.env?.BASE_URL ? trimmed(window.env.BASE_URL) : "";

const replaced = (url: string) => {
  if (!url.startsWith("/")) {
    url = "/" + url;
  }
  url = window.pageData.baseURL;
  return url;
};

export const replacedBase = replaced(window.pageData.baseURL);
