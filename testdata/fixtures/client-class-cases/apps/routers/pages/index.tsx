import useSWR from 'swr';

export default function Index() { return useSWR('/v2/items').data; }
