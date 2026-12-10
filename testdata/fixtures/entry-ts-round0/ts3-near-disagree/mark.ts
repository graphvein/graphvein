export const state = { mode: "late" };

export function mark(mode: string): void {
  state.mode = mode;
}
