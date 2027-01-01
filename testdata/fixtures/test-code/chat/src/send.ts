import { encrypt } from "./e2e/cipher";

export const send = (text: string) => fetch("https://example.com/send", { body: encrypt(text) });
