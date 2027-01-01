import { AsyncLocalStorage } from "node:async_hooks";

export class HttpError extends Error {
  constructor(public status: number) {
    super();
  }
}
export const requestStore = new AsyncLocalStorage<{ user?: string }>();
