import { createContext, useContext } from 'react';
const Session = createContext({ send: (options: object) => undefined as unknown });
export const useSession = () => useContext(Session);
