export type Handlers<T> = { [type in keyof T]: () => void };
export function Amp() { return <p>a</p>; }
export function AfterAmp() {}
