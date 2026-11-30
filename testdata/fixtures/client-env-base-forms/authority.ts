// Row EB-R1: a scheme followed directly by a dynamic piece stays unclaimed.
export function a1() { return fetch(`http://${process.env.EB_A ?? ""}/api/eb`); }
export function a2(host: string) { return fetch(`https://${host}/api/eb`); }
export function a3() { return fetch(`${process.env.EB_A}:8080/api/eb`); }
