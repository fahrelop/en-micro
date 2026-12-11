// Mock Admin API, served only when EM_API_URL is unset. When it is set,
// next.config.ts rewrites /api/* to the real controller before this runs.
import { handle } from "@/mock/handler";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

const h = (req: Request) => handle(req);
export { h as GET, h as POST, h as PUT, h as DELETE };
