// The names of the remote procedure frameworks (ADR 0104) as users write
// them. The server sends the framework attribute; a name not listed here is
// shown as it is stored. internal/extract/rpc holds the same list.
const NAMES: Record<string, string> = { trpc: "tRPC", "effect-rpc": "Effect RPC" };

/** frameworkName is the name to show for a stored framework value. */
export function frameworkName(framework: string): string {
  return NAMES[framework] ?? framework;
}
