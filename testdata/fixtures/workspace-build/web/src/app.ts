import { load } from '@ws/shared';
import * as query from '@ws/shared/query';
import { getSite } from '@ws/api-client';
import { here } from '@ws/globbed';

export function boot() {
  load('1');
  query.useQuery();
  getSite('1');
  return here;
}
