import { createRouter } from "../trpc";
import guest, { me, renameProcedure } from "./user.procedure";

export default createRouter({ me, rename: renameProcedure, guest });
