import { describe, expect, it, vi } from 'vitest'
vi.mock('@/api/admin/accounts', () => ({ getAntigravityDefaultModelMapping: vi.fn() }))
import { buildModelMappingObject, getModelsByPlatform, getPresetMappingsByPlatform } from '../useModelWhitelist'
describe('Claude 5.6 model presets', () => {
  it.each(['opus', 'sonnet'])('preserves %s in the allowlist and Bedrock mappings', (family) => {
    const model = 'claude-' + family + '-5-6'
    const models = getModelsByPlatform('anthropic')
    expect(models).toContain(model)
    expect(buildModelMappingObject('whitelist', models, [])?.[model]).toBe(model)
    expect(getPresetMappingsByPlatform('anthropic')).toContainEqual(expect.objectContaining({ from: model, to: model }))
    expect(getPresetMappingsByPlatform('bedrock')).toContainEqual(expect.objectContaining({ from: model, to: 'global.anthropic.' + model }))
  })
})
