import type { SupabaseClient } from '@supabase/supabase-js'
import { adminClient, fake, userClient } from './clients'

export class Initialized {
  private db = userClient()
  yesInitialized() {
    return this.db.from('items').select()
  }
}

export class Later {
  private client: any = null
  private async connect() {
    if (this.client) return
    const sdk = await import('@supabase/supabase-js')
    this.client = sdk.createClient(process.env.SUPABASE_URL!, process.env.SUPABASE_ANON_KEY!)
  }
  async yesLoaded() {
    await this.connect()
    return this.client.from('items').select()
  }
}

async function loadPeer(name: string, load: () => Promise<any>) {
  try {
    return await load()
  } catch {
    throw new Error(name)
  }
}

export class Peer {
  private peer: any
  private async connect() {
    const sdk = await loadPeer('supabase', () => import('@supabase/supabase-js'))
    this.peer = sdk.createClient(process.env.SUPABASE_URL!, process.env.SUPABASE_ANON_KEY!)
  }
  async yesLoader() {
    return this.peer.rpc('ping')
  }
}

export class Api {
  constructor(private readonly api: SupabaseClient) {}
  yesConstructor() {
    return this.api.from('items').select()
  }
}

export function createApi(client: SupabaseClient) {
  return new Api(client)
}

export const api = createApi(userClient())

export class Mocked {
  mocked: any
  constructor(client: any) {
    this.mocked = client
  }
  noMockedField() {
    return this.mocked.from('items').select()
  }
}

export const mocked = new Mocked(fake)

export class Twice {
  private twice: any
  constructor(admin: boolean) {
    this.twice = userClient()
    if (admin) this.twice = adminClient()
  }
  noTwoValues() {
    return this.twice.from('items').select()
  }
}

export class Outside {
  outside = userClient() as any
  noWrittenOutside() {
    return this.outside.from('items').select()
  }
}

const outside = new Outside()
outside.outside = fake

export class Base {
  protected based = userClient()
  noSubclass() {
    return this.based.from('items').select()
  }
}

export class Derived extends Base {}

export class NotBuilt {
  constructor(private readonly injected: SupabaseClient) {}
  noInjected() {
    return this.injected.from('items').select()
  }
}
