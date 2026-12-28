import type { NextApiRequest, NextApiResponse } from "next";
import { cors, runMiddleware, verifyUser } from "../../../lib/run";

export default async function handler(req: NextApiRequest, res: NextApiResponse) {
  await runMiddleware(req, res, cors);
  const user = await verifyUser(req, res);
  if (!user) return;
  res.status(200).json(user);
}
