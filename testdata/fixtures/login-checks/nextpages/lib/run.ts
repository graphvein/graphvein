import type { NextApiRequest, NextApiResponse } from "next";
import Cors from "cors";

export const cors = Cors({ methods: ["GET"] });

// The way the Next.js documentation runs an Express middleware.
export function runMiddleware(req: NextApiRequest, res: NextApiResponse, fn: Function) {
  return new Promise((resolve, reject) => {
    fn(req, res, (result: any) => {
      if (result instanceof Error) {
        return reject(result);
      }
      return resolve(result);
    });
  });
}

// It answers itself and gives nothing back.
export async function verifyUser(req: NextApiRequest, res: NextApiResponse) {
  const token = req.headers.authorization;
  if (!token) {
    res.status(401).json({ error: "login" });
    return null;
  }
  return { token };
}
