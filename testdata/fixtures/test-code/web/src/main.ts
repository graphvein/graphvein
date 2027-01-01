import { used } from "./testkit/used";
import { total } from "./total";
import { shape } from "./checks/shape";

export const main = async () => [await used(), await total(), shape];
