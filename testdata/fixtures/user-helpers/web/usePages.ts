import { stringify } from 'query-string';
import useSWRInfinite from 'swr/infinite';
import { fetchPage } from './fetchPage';
// A hook around a library: the key has a query another library builds.
const usePages = (path: string, query?: object) => {
  const key = (page: number, before: { next?: number } | null) => {
    if (before && !before.next) return null;
    return `${path}?${stringify({ page, ...query })}`;
  };
  return useSWRInfinite(key, fetchPage);
};
export default usePages;
