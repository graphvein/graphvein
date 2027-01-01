import { encrypt } from "./cipher";

self.onmessage = (e) => fetch("https://example.com/keys", { body: encrypt(e.data) });
