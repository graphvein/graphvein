import axios from "axios";

const here = axios.create({ baseURL: "." });

export const charge = () => here.post("/charge");
export const refund = () => fetch("./api/refund", { method: "POST" });
export const above = () => fetch("../charge", { method: "POST" });
