import { Effect, Stream } from "effect";
import type { RpcClient } from "effect/rpc";
import { Api, runtime } from "./client";
import { METHODS, PING } from "./tags";

interface Connection {
  readonly client: Effect.Success<typeof Api>;
}

const send = Effect.fn("send")(function* (connection: Connection, tag, payload) {
  const methods = connection.client;
  const method = methods[tag];
  return yield* method(payload);
});

export const request = (tag, payload?) => Api.use((client) => send({ client }, tag, payload));

export const command = (options: { tag; payload?; execute?: () => Effect.Effect<unknown> }) =>
  runtime.runPromise(options.execute?.() ?? request(options.tag, options.payload));

const whenReady = (tag, ready: boolean) => {
  if (!ready) return Effect.void;
  return request(tag);
};

export const callHelper = () => runtime.runPromise(request(METHODS.usersGet, { id: "2" }));

export const callHelperText = () => runtime.runPromise(request("ListUsers"));

export const callOptions = () => command({ tag: METHODS.filesWrite, payload: { path: "e" } });

/** The command runs execute and not the procedure of its tag. */
export const callExecute = () => command({ tag: PING, execute: () => Effect.void });

/** The same beside a spread, and with a method. */
export const callExecuteBesideSpread = (payload?) =>
  command({ ...(payload === undefined ? {} : { payload }), tag: PING, execute: () => Effect.void });
export const callExecuteMethod = () =>
  command({
    tag: PING,
    execute() {
      return Effect.void;
    },
  });

/** A spread adds the keys written in it and no others: the procedure runs. */
export const callBesideSpread = (label?: string) =>
  command({ tag: METHODS.filesWrite, payload: { path: "e" }, ...(label === undefined ? {} : { label }), ...(label && { payload: { path: label } }) });

/** A spread that may hold execute, and one that is not read. */
export const callSpreadExecute = (execute?) => command({ tag: PING, ...(execute === undefined ? {} : { execute }) });
export const callSpreadUnread = (rest) => command({ tag: PING, ...rest });

/** What execute itself calls is a call of its own. */
export const callInsideExecute = () => command({ tag: PING, execute: () => request("ListUsers") });

export const callCondition = () => runtime.runPromise(whenReady(PING, true));

const watch = (sessions, tag) =>
  sessions.pipe(
    Stream.flatMap((session) => {
      const method = (tag === METHODS.usersGet ? session.cached : session.client[tag]) as () => Stream.Stream<unknown>;
      return method();
    }),
  );

const sessions = Stream.fromEffect(Effect.map(Api, (client) => ({ client })));

export const callUnreadClient = () => runtime.runPromise(watch(sessions, METHODS.usersWatch).pipe(Stream.runDrain));

/** The text is no constant of a procedure: another function could mean another thing with it. */
export const callUnreadText = () => runtime.runPromise(watch(sessions, "files.read").pipe(Stream.runDrain));

const labels = { [METHODS.usersGet]: "Get a user" };
export const label = (tag) => labels[tag];
export const noCall = () => label(METHODS.usersGet);
