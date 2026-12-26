import request from "./request";

const requests = { session: request };

export function endSession(id: string) {
  return requests.session.delete(`/sessions/${id}`);
}

export function forget(id: string) {
  return request.delete(`/devices/${id}`);
}
