export const agents = ({ path = '', options }: { path?: string; options?: object }) => {
  let url = `/api/agents`;

  if (path && path !== '') {
    url += `/${path}`;
  }

  if (options && Object.keys(options).length > 0) {
    const queryParams = new URLSearchParams(options as Record<string, string>).toString();
    url += `?${queryParams}`;
  }

  return url;
};

export const revertAgentVersion = (agentId: string) => `${agents({ path: `${agentId}/revert` })}`;
export const picked = ({ id, kind: type = 'a' }: { id: string; kind?: string }) => `/api/picked/${type}/${id}`;
export const rested = ({ id, ...rest }: { id: string }) => `/api/rested/${id}`;
export const branchy = ({ a, b, c, d }: { a?: string; b?: string; c?: string; d?: string }) => {
  let url = '/api/branchy';
  if (a) {
    url += `/${a}`;
  }
  if (b) {
    url += `/${b}`;
  }
  if (c) {
    url += `/${c}`;
  }
  if (d) {
    url += `/${d}`;
  }
  return url;
};
export const elseSegment = ({ id }: { id?: string }) => {
  let url = '/api/agents';
  if (!id) {
    url += '/categories';
  } else {
    url += `/${id}`;
  }
  return url;
};
export const suffixed = ({ kind }: { kind?: string }) => {
  let url = '/api/agents';
  if (kind) {
    url += `-${kind}`;
  }
  return url;
};
export const named = ({ kind }: { kind?: string }) => {
  let url = '/api/agents';
  if (kind !== 'all') {
    url += `/${kind}`;
  }
  return url;
};
