import { api } from "./api";

export function Posts({ id }: { id: string }) {
  const utils = api.useUtils();
  const all = api.post.all.useQuery();
  const [post] = api.post.byId.useSuspenseQuery({ id });
  const create = api.post.create.useMutation({
    // Only the cache: no procedure runs (TR-C2, no record).
    onSuccess: () => utils.post.all.invalidate(),
  });
  api.article.onAdd.useSubscription(undefined, { onData: () => {} });
  api.post.comments.list.useQuery();
  api.post.comments.votes.up.useMutation();
  api.post.drafts.list.useQuery();
  api.post["with-dash"].useQuery();
  api.reports.daily.useQuery();
  api.stats.total.useQuery();
  api.tag.list.useQuery();
  api.tag.one.useMutation();
  api.tag.add.useMutation();
  api.tag.posts.useQuery();
  api.tag.related.useQuery();
  api.tag.groups.one.useQuery();
  const { post: posts } = api;
  posts.count.useQuery();
  const nested = api.post.comments;
  nested.list.useQuery();
  const preload = async () => {
    await utils.post.byId.fetch({ id });
    await utils.client.post.create.mutate({ title: "from utils" });
    if (id) await utils.user.me.prefetch();
  };
  const both = api.useQueries((t) => [t.post.all(), t.user.guest()]);
  return (
    <button onClick={preload}>
      {all.data?.length} {String(post)} {create.status} {both.length}
    </button>
  );
}
