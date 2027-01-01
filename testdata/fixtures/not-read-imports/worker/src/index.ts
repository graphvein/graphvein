// FN-E6: one function answers every request.
export default {
  async fetch(request: Request): Promise<Response> {
    return new Response(new URL(request.url).pathname);
  },
};
