import { getArticle } from './api/generated/articles/articles';
export function open(slug: string) {
  return getArticle(slug);
}
