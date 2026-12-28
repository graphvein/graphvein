import { getServerProfile } from "@/lib/data/profile";

export async function GET() {
  try {
    const profile = await getServerProfile();
    return Response.json(profile);
  } catch (error: any) {
    return Response.json({ message: error.message }, { status: error.status || 500 });
  }
}
