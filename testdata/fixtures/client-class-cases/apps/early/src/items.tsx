import useSWR from 'swr';

export const Items = () => useSWR('/items').data;
