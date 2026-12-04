// Helpers of wrapper-members.ts (row FI-16, T111; the langflow getFetchCredentials shape).
const FLAG = globalThis.location === undefined;
export function fetchCredentials(): RequestCredentials | undefined {
  return FLAG ? 'include' : undefined;
}
export function unknownCredentials(): RequestCredentials | undefined {
  return FLAG ? 'include' : (globalThis as { creds?: RequestCredentials }).creds;
}
export function bogusCredentials(): RequestCredentials {
  return (FLAG ? 'bogus' : 'include') as RequestCredentials;
}
export const MODE = FLAG ? 'cors' : 'same-origin';
