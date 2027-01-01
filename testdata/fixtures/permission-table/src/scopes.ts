import { METHODS } from "./rpcs";

export const GUEST_SCOPES = { [METHODS.list]: "notes:read" } as const;
// Every procedure with what its caller needs; server.open has no entry.
export const REQUIRED_SCOPES = {
  ...GUEST_SCOPES,
  [METHODS.save]: "notes:write",
  [METHODS.drop]: "notes:write",
  [METHODS.ping]: "public",
} as const;
// Two entries are no table of the procedures.
export const LABELS = { [METHODS.list]: "List", [METHODS.save]: "Save" };
