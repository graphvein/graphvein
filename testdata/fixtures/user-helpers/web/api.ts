// T163 declared helper fixture: functions whose request the source does not
// show; graphvein.yaml says where each one takes its path from.
import { useMemo } from 'react';
import { useSession } from './session';
// Unpacks its options in the parameter list and keeps them in useMemo.
export function useQueryApi<T>({ path, params }: { path: string; params?: object }): T {
  const { send } = useSession();
  const options = useMemo(() => ({ address: path, params }), [path, params]);
  return send(options) as T;
}
// The path is in the rest of the pattern, the method has a name.
export function call({ method = 'GET', ...rest }: { method?: string; url: string; data?: unknown }) {
  const { send } = useSession();
  return send({ method, ...rest });
}
// Two positions: the path and the options.
export function useOpen(path: string, options?: { verb?: string }) {
  const { send } = useSession();
  return send({ address: path, options });
}
// Writes the name it unpacks: declared, refused.
export function rewriting({ path }: { path: string }) {
  path = path.trim();
  return useSession().send({ address: path });
}
// Has no such property: declared, refused.
export function other({ address }: { address: string }) {
  return useSession().send({ address });
}
