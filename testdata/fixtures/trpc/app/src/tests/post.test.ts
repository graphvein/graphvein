import { postRouter } from "../server/routers/post";

const caller = postRouter.createCaller({ user: "test" });

export async function testAll() {
  return caller.all();
}
