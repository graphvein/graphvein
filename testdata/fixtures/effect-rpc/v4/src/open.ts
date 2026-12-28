import { Effect, Schema } from "effect";
import { Rpc, RpcClient, RpcGroup, RpcServer } from "effect/rpc";
import { ProtocolLive } from "./protocol";
import { METHODS } from "./tags";

const JobsRun = Rpc.make(METHODS.jobsRun, { payload: { job: Schema.String } });
const JobsStop = Rpc.make(METHODS.jobsStop);
const jobs = [JobsRun, JobsStop];

/** Built when the code runs. */
export const Jobs = RpcGroup.make(...jobs.filter((rpc) => rpc._tag.startsWith("jobs.")));

export const JobsLive = Jobs.toLayer({
  [METHODS.jobsRun]: () => Effect.void,
  [METHODS.jobsStop]: () => Effect.void,
});

export const jobsServer = RpcServer.layer(Jobs);

export const callOpen = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const client = yield* RpcClient.make(Jobs);
      yield* client[METHODS.jobsRun]({ job: "a" });
    }).pipe(Effect.provide(ProtocolLive), Effect.scoped),
  );

export const callOpenUnknown = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const client = yield* RpcClient.make(Jobs);
      yield* (client as any).Same();
    }).pipe(Effect.provide(ProtocolLive), Effect.scoped),
  );

const make = <Tag extends string>(tag: Tag) => Rpc.make(tag, { success: Schema.String });
export const Made = RpcGroup.make(make("Made"));

/** The unread part stands between two procedures and could replace the first. */
export const Mixed = RpcGroup.make(Rpc.make("First"), ...Object.values({ JobsRun, JobsStop }), Rpc.make("Last"));
export const MixedLive = Mixed.toLayer({ ...{ First: () => Effect.void }, Last: () => Effect.void, "jobs.run": () => Effect.void, "jobs.stop": () => Effect.void });

export const callMixed = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const once = yield* Effect.cached(RpcClient.make(Mixed));
      const client = yield* once;
      yield* client.First();
      yield* client.Last();
    }).pipe(Effect.provide(ProtocolLive), Effect.scoped),
  );

/** A function builds the group; the class is what holds it. */
const collect = (tree: Record<string, any>) => RpcGroup.make(...Object.values(tree));
const reports = { list: Rpc.make("reports.list") };
export class Reports extends collect(reports) {}
export const ReportsLive = Reports.toLayer({ "reports.list": () => Effect.void } as any);

export const callBuilt = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const client: any = yield* RpcClient.make(Reports);
      yield* client["reports.list"]();
    }).pipe(Effect.provide(ProtocolLive), Effect.scoped),
  );

/** One handlers object behind two groups filtered from one list. */
const boards = [Rpc.make("boards.list"), Rpc.make("boards.save"), Rpc.make("cards.list"), Rpc.make("labels.list")];
const DONE = new Set<string>(["labels.list"]);
const PREFIXES = ["boards"] as const;
const isBoard = (rpc: { _tag: string }) => PREFIXES.some((prefix) => rpc._tag.startsWith(`${prefix}.`));
const isOther = (rpc: { _tag: string }) => !isBoard(rpc);
const remaining = boards.filter((rpc) => !DONE.has(rpc._tag));
export const Boards = RpcGroup.make(...remaining.filter(isBoard));
export const Cards = RpcGroup.make(...remaining.filter(isOther));
const boardHandlers: any = { "boards.list": () => Effect.void, "boards.save": () => Effect.void, "cards.list": () => Effect.void };
export const BoardsLive = Boards.toLayer(boardHandlers);
export const CardsLive = Cards.toLayer(boardHandlers);

/** A condition that is not read: either group may hold the procedure. */
const notes = [Rpc.make("notes.list")];
const early = (rpc: { _tag: string }) => rpc._tag.length < 4;
export const Early = RpcGroup.make(...notes.filter((rpc) => early(rpc)));
export const Late = RpcGroup.make(...notes.filter((rpc) => !early(rpc)));
const noteHandlers: any = { "notes.list": () => Effect.void };
export const EarlyLive = Early.toLayer(noteHandlers);
export const LateLive = Late.toLayer(noteHandlers);
