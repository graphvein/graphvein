import type { NextApiRequest, NextApiResponse } from "next";
import { cors, runMiddleware } from "../../../lib/run";

export default async function handler(req: NextApiRequest, res: NextApiResponse) {
  await runMiddleware(req, res, cors);
  res.status(200).json({});
}
