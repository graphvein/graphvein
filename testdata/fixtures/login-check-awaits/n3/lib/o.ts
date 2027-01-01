import { getServerSession } from "next-auth";
export const authOptions = { providers: [] };
export const session = () => getServerSession(authOptions);
export async function mustSync() { const s = await getServerSession(authOptions); if (!s) throw new Error("no"); return s; }
