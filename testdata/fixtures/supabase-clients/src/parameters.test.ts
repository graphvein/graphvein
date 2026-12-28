import { fake, userClient } from './clients'
import { noOnlyTests, yesMockInTests } from './parameters'

test('callers in tests', async () => {
  await noOnlyTests(userClient())
  await yesMockInTests(fake)
})
