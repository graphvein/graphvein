import useSWR from 'swr'
const fetcher = (url: string) => fetch(url).then(r => r.json())
export function Items() {
  const { data } = useSWR('https://svc:{{P:swr-user}}@api.example.net/api/items?token={{P:swr-query}}', fetcher)
  return <a href="https://svc:{{P:jsx-attribute}}@api.example.net/z?token={{P:jsx-query}}">{data}</a>
}
