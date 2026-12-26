import { z } from 'zod';

const Input = z.object({ name: z.string() });

export const save = (req: any, res: any) => {
  const input = Input.parse(req.body);
  res.status(201).json({ name: input.name });
};

export function createHandlers(deps: any) {
  async function list(req: any, res: any) {
    res.json({ keys: deps.keys });
  }
  return {
    list,
    async add(req: any, res: any) {
      if (req.query.s === 'no') return res.status(400).json({ error: 'name' });
      return res.status(201).json({ id: 1 });
    },
    echo: (req: any, res: any) => res.json({ s: req.query.s }),
  };
}

export const mark = (req: any, res: any, next: any) => {
  res.status(202);
  next();
};

export const check = (deps: any) => (req: any, res: any, next: any) => {
  if (req.query.s === deps.no) return res.status(401).json({ message: 'no' });
  next();
};

export const deny = (req: any, res: any, next: any) => {
  res.status(403).json({ no: 1 });
};

export const denies = (deps: any) => (req: any, res: any, next: any) => {
  if (req.query.s === 'no') return res.status(403).json({ no: 1 });
  return res.status(404).json({ no: 1 });
};

export const ends = (req: any, res: any, next: any) => {
  const end = res.end;
  res.end = function (...a: any[]) {
    this.statusCode = 299;
    return end.apply(this, a);
  };
  next();
};

export const passes = (req: any, res: any, next: any) => {
  req.seen = true;
  next();
};

export const wrap = (fn: any) => (req: any, res: any, next: any) => Promise.resolve(fn(req, res, next)).catch(next);

export const ping = (req: any, res: any) => {
  res.json({ pong: 1 });
};

export const page = (n: number) => (req: any, res: any) => res.status(203).json({ page: n });
