import { memo } from 'react';
import { useSession } from './session';
// Components that send a request to the path in an attribute.
export function Field({ apiPath, label }: { apiPath?: string; label: string }) {
  const { send } = useSession();
  return <button onClick={() => send({ address: apiPath, label })}>{label}</button>;
}
export function Switch(props: { to: string; verb?: string }) {
  const { send } = useSession();
  return <button onClick={() => send(props)}>on</button>;
}
// An imported memo component has no edge to its function: declared, not found.
export const Kept = memo(Switch);
export function Plain() {
  return <button>plain</button>;
}
