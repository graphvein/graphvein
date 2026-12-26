'use client';
import useSWR from 'swr';

export default function Page() { return useSWR('/items').data; }
