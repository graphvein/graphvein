import { make } from "../http";
export const users = make();
users.get("/u", (req: any, res: any) => res.json([1]));
