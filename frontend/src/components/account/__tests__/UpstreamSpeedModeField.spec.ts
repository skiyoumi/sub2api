import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import UpstreamSpeedModeField from '../UpstreamSpeedModeField.vue'
import { readChiyiSpeedMode, withChiyiSpeedMode } from '../upstreamSpeedMode'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('Chiyi upstream speed mode', () => {
  it('defaults to off and lets the administrator select following mode', async () => {
    const wrapper = mount(UpstreamSpeedModeField)
    const input = wrapper.get('select')
    expect((input.element as HTMLSelectElement).value).toBe('')
    expect(wrapper.get('label').attributes('for')).toBe(input.attributes('id'))
    await input.setValue('follow')
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual(['follow'])
  })

  it('keeps protocol settings scoped and preserves unrelated runtime extras', () => {
    const source = { runtime_key: 123, chiyi_speed_mode: 'observe' }
    expect(withChiyiSpeedMode(source, 'openai', 'apikey', 'follow')).toEqual({ runtime_key: 123, chiyi_speed_mode: 'follow' })
    expect(withChiyiSpeedMode(source, 'openai', 'apikey', '')).toEqual({ runtime_key: 123 })
    expect(withChiyiSpeedMode(source, 'anthropic', 'apikey', 'follow')).toEqual({ runtime_key: 123 })
    expect(withChiyiSpeedMode(source, 'openai', 'oauth', 'follow')).toEqual({ runtime_key: 123 })
    expect(withChiyiSpeedMode(undefined, 'openai', 'apikey', '')).toBeUndefined()
    expect(source.chiyi_speed_mode).toBe('observe')
    expect(readChiyiSpeedMode(source)).toBe('observe')
    expect(readChiyiSpeedMode({ chiyi_speed_mode: true })).toBe('')
  })
})
