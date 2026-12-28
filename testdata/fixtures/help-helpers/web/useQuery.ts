import { useMemo } from 'react';
import { useSession } from './session';
const useQuery = ({ path, params }: { path: string; params?: object }) => {
  const { send } = useSession();
  const options = useMemo(() => ({ address: path, params }), [path, params]);
  return send(options);
};
export default useQuery;
