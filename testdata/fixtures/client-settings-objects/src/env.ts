import { createEnv } from '@t3-oss/env-core';
import { createEnv as createNextEnv } from '@t3-oss/env-nextjs';
import { z } from 'zod';
import { presets } from './presets';

export const env = createEnv({
  client: {
    PUBLIC_API: z.string().optional(),
    PUBLIC_EMPTY: z.string().url().default(''),
    PUBLIC_PATH: z.string().default('/v9'),
    PUBLIC_TRIMMED: z.string().transform((v) => v + '/v9'),
    PUBLIC_FIXED: z.string(),
  },
  runtimeEnv: {
    PUBLIC_API: process.env.PUBLIC_API_URL,
    PUBLIC_EMPTY: process.env.PUBLIC_EMPTY,
    PUBLIC_PATH: process.env.PUBLIC_PATH,
    PUBLIC_TRIMMED: process.env.PUBLIC_TRIMMED,
    PUBLIC_FIXED: '/v9' as string,
    PUBLIC_UNKNOWN: process.env.PUBLIC_UNKNOWN,
  },
});

export const whole = createEnv({ client: { VITE_API: z.string() }, runtimeEnv: import.meta.env });

export const next = createNextEnv({
  server: { SERVER_API: z.string() },
  client: { NEXT_PUBLIC_API: z.string() },
  experimental__runtimeEnv: { NEXT_PUBLIC_API: process.env.NEXT_PUBLIC_API },
});

export const spread = createEnv({ ...presets, client: { PUBLIC_API: z.string() }, runtimeEnv: process.env });
