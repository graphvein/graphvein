import axios from "axios";

export async function fetchEvents() {
  const res = await axios.get(`${process.env.EVENTS_API}/events`);
  return res.data;
}
