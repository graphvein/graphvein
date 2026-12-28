import { createContext, useContext } from 'react';
type Session = { send: (options: object) => unknown };
const SessionContext = createContext<Session>({ send: () => undefined });
export const useSession = () => useContext(SessionContext);
