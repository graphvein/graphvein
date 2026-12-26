import { useEffect, useState } from 'react';
import useSWR from 'swr';
import useSWRInfinite from 'swr/infinite';
import { send } from './request';

const fetcher = (url: string) => fetch(url).then((r) => r.json());

// HP-2: the request stands in a function of the hook.
export function useLoad(url: string, enabled = true) {
  const [data, setData] = useState<unknown>();
  useEffect(() => {
    const run = async () => setData(await (await fetch(url)).json());
    if (enabled) void run();
  }, [url, enabled]);
  return data;
}

export const useItems = (path: string | null, options?: object) => useSWR(path ? `/api${path}` : null, fetcher, options);

// HP-5: one address for every page.
export const usePages = (endpoint: string, more?: string) => {
  return useSWRInfinite((index: number, previous: { last?: boolean } | null) => {
    if (previous && previous.last) return null;
    const query = `page=${index + 1}`;
    return `${endpoint}?${query}${more ? `&${more}` : ''}`;
  }, fetcher);
};

export const usePagesByName = (endpoint: string) => {
  const key = (index: number) => `${endpoint}?page=${index}`;
  return useSWRInfinite(key, fetcher);
};

// HP-U: the page is part of the path.
export const useNumbered = (endpoint: string) => useSWRInfinite((index: number) => `${endpoint}/${index}?all`, fetcher);

// HP-3 and HP-7: a component that saves only with submit.
export const Field = ({ path, label = '', submit = false }: { path: string; label?: string; submit?: boolean }) => {
  useEffect(() => {
    if (submit) void send({ path, data: label });
  }, [path, label, submit]);
  return <span>{label}</span>;
};

export function Slider(props: { url: string; title?: string }) {
  const { data } = usePages(props.url);
  return <p>{props.title}{String(!!data)}</p>;
}

// HP-3: children and a class name are attributes too.
export const Boxed = ({ path, children, className }: { path: string; children?: unknown; className?: string }) => {
  useEffect(() => {
    void send({ path, method: children || className ? 'PUT' : 'POST' });
  }, [path, children, className]);
  return <b>{String(!!children)}</b>;
};

// HP-7: a function declaration is there before the branch that leaves.
export function Hoisted({ url, hidden }: { url: string; hidden?: boolean }) {
  useEffect(() => { void load(); }, []);
  if (hidden) return null;
  async function load() { await fetch(url); }
  return <i />;
}
