import { useSession } from './session';
export function Field({ apiPath, label }: { apiPath: string; label: string }) {
  const { send } = useSession();
  return <button onClick={() => send({ address: apiPath, label })}>{label}</button>;
}
