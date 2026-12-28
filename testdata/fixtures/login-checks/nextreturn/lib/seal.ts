import crypto from "node:crypto";
import jwt from "jsonwebtoken";

const SALT = 16;
const TAG = 16;
const START = SALT + TAG;

const keyOf = (secret: string, salt: Buffer) => crypto.scryptSync(secret, salt, 32);

// What this makes of a token that is not there is no valid token.
export function decrypt(value: any, secret: string) {
  const bytes = Buffer.from(String(value), "base64");
  const decipher = crypto.createDecipheriv("aes-256-gcm", keyOf(secret, bytes.subarray(0, SALT)), bytes.subarray(0, 12));
  decipher.setAuthTag(bytes.subarray(SALT, START));
  return decipher.update(bytes.subarray(START)) + decipher.final("utf8");
}

export function readSealed(token: any) {
  try {
    return jwt.verify(decrypt(token, process.env.APP_SECRET ?? "x"), process.env.APP_SECRET ?? "x") as any;
  } catch {
    return null;
  }
}
