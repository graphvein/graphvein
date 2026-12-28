import { Effect, Schema, Stream } from "effect";
import type { RpcClientError } from "effect/rpc/RpcClientError";
import { Rpc, RpcClient, RpcGroup, RpcSchema, Unsure } from "./library";
import { ProtocolLive } from "./protocol";

/** Functions that make a procedure of the name they are given (ER-P6). */
const make = <const Tag extends string, S extends Schema.Top>(tag: Tag, payload: Schema.Struct.Fields, success: S) => Rpc.make(tag, { payload, success });
const plain = <const Tag extends string>(tag: Tag) => make(tag, {}, Schema.String);

/** Lists of procedures (ER-G6). */
const reading = [plain("books.list"), make("books.watch", {}, RpcSchema.Stream(Schema.String, Schema.Never))] as const;
export const bookRpcs = [...reading, make("books.save", { title: Schema.String }, Schema.Number)] as const;
export const Books = RpcGroup.make(...bookRpcs, plain("books.drop"));
export const BooksLive = Books.toLayer({
  "books.list": () => Effect.succeed("a"),
  "books.watch": () => Stream.empty,
  "books.save": () => Effect.succeed(1),
  "books.drop": () => Effect.succeed("b"),
});

/** A list of groups. */
const Pens = RpcGroup.make(plain("pens.list"));
const Inks = RpcGroup.make(plain("inks.list"));
const both = [Pens, Inks] as const;
export const Desk = RpcGroup.make().merge(...both);

/** The file changes the list, so the group may have more (ER-G4). */
const pushed: any[] = [plain("pushed.first")];
pushed.push(plain("pushed.second"));
export const Pushed = RpcGroup.make(...pushed);

/** The name is not the text that is given (ER-P2). */
const prefixed = (tag: string) => Rpc.make(`shop.${tag}`);
const usual = (tag = "usual") => Rpc.make(tag);
const either = (tag: string) => {
  if (tag.length > 20) return Rpc.make("long");
  return Rpc.make(tag);
};
export const Shop = RpcGroup.make(prefixed("open"), usual(), either("either"));

export const callList = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const client = yield* RpcClient.make(Books);
      yield* client["books.list"]({});
      yield* client["books.save"]({ title: "a" });
      yield* client["books.watch"]({}).pipe(Stream.runDrain);
    }).pipe(Effect.provide(ProtocolLive), Effect.scoped),
  );

export const callDesk = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const client = yield* RpcClient.make(Desk);
      yield* client["inks.list"]({});
    }).pipe(Effect.provide(ProtocolLive), Effect.scoped),
  );

/** A flat client that a type of the group's procedures describes (ER-C6). */
type BookRpcs = RpcGroup.Rpcs<typeof Books>;
type BookClient = RpcClient.RpcClient.Flat<BookRpcs, RpcClientError>;
const withBooks = <A, E>(use: (client: BookClient) => Effect.Effect<A, E>) =>
  Effect.runPromise(RpcClient.make(Books, { flatten: true }).pipe(Effect.map((client: BookClient): BookClient => client), Effect.flatMap(use), Effect.provide(ProtocolLive), Effect.scoped));

export const callFlatType = () => withBooks((client) => client("books.drop", {}));

/** Not read: the name may come from either package (ER-L1). */
export const callUnsure = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const client = yield* (Unsure as any).make(Books);
      yield* client["books.list"]({});
    }).pipe(Effect.provide(ProtocolLive), Effect.scoped) as Effect.Effect<void>,
  );
