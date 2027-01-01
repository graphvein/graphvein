import { HttpRouter } from "effect/http";
import { onlyTested } from "./routes";

export const tested = () => HttpRouter.toWebHandler(onlyTested as never);
