import { env } from "./env.mjs";

export const whole = () => fetch("/api/health");
export const same = () => fetch(`${env.NEXT_PUBLIC_BASE_PATH ?? ""}/api/health`);
export const other = () => fetch(`${env.NEXT_PUBLIC_API_URL ?? ""}/api/health`);
