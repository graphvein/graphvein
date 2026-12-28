// The one place that says whether this browser shows what the user's agent
// wrote or read. A switch for it comes later; until then it is always shown.
// Where it is false, a view shows nothing of the agent and asks for nothing.

/** useAgentContent says whether text of the user's agent is shown. */
export function useAgentContent(): boolean {
  return true;
}
