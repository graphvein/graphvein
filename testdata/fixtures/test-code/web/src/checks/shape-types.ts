import { expectTypeOf, test } from "vitest";
import { shape } from "./shape";

test("sides", () => expectTypeOf(shape.sides).toBeNumber());
