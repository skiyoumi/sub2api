import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import UsageFastBadge from '../UsageFastBadge.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => ({
    'usage.serviceTier': '服务档位',
    'usage.serviceTierPriority': 'Fast',
    'usage.serviceTierUltrafast': 'Ultrafast',
    'usage.serviceTierFree': '免费'
  })[key] ?? key })
}))

describe('UsageFastBadge', () => {
  it.each([
    ['ultrafast', true, 'Ultrafast · 免费'],
    ['ultrafast', false, 'Ultrafast'],
    ['fast', true, 'Fast · 免费'],
  ])('uses a Chiyi %s declaration even when the response body is default', (speed, freeServiceTier, expected) => {
    const wrapper = mount(UsageFastBadge, {
      props: { serviceTier: 'standard', upstreamServiceTier: 'default', freeServiceTier,
        upstreamSpeedMetadata: { source: 'chiyi_headers', basis: 'dispatch_declaration', status: 'valid', speed, applied: true } },
      global: { stubs: { Icon: true } }
    })
    expect(wrapper.text()).toBe(expected)
    expect(wrapper.attributes('title')).toBe(`服务档位: ${expected}`)
  })

  it.each(['standard', 'unknown'])('does not invent a Fast hit for Chiyi speed %s', speed => {
    const wrapper = mount(UsageFastBadge, {
      props: { serviceTier: 'priority', upstreamServiceTier: 'ultrafast', freeServiceTier: true,
        upstreamSpeedMetadata: { source: 'chiyi_headers', basis: 'dispatch_declaration', status: 'valid', speed, applied: true } }
    })
    expect(wrapper.find('[data-testid="usage-fast-badge"]').exists()).toBe(false)
  })

  it('does not label upstream-free declarations as locally free in observe mode', () => {
    const wrapper = mount(UsageFastBadge, {
      props: { serviceTier: 'priority', freeServiceTier: false,
        upstreamSpeedMetadata: { source: 'chiyi_headers', basis: 'dispatch_declaration', status: 'valid', speed: 'fast', billing: 'free', applied: false } },
      global: { stubs: { Icon: true } }
    })
    expect(wrapper.text()).toBe('Fast')
  })
  it.each([null, 'standard', 'priority'])('shows upstream-confirmed Ultrafast even when billing tier is %s', serviceTier => {
    const wrapper = mount(UsageFastBadge, {
      props: { serviceTier, upstreamServiceTier: 'ultrafast', freeServiceTier: false },
      global: { stubs: { Icon: true } }
    })
    expect(wrapper.text()).toBe('Ultrafast')
  })
  it.each([
    ['priority', true, 'Fast · 免费'],
    ['fast', true, 'Fast · 免费'],
    ['ultrafast', true, 'Ultrafast · 免费'],
    ['priority', false, 'Fast'],
    ['ultrafast', false, 'Ultrafast']
  ])('shows the recorded tier and free status for %s / %s', (serviceTier, freeServiceTier, label) => {
    const wrapper = mount(UsageFastBadge, { props: { serviceTier, freeServiceTier }, global: { stubs: { Icon: true } } })
    expect(wrapper.text()).toBe(label)
    expect(wrapper.attributes('title')).toBe(`服务档位: ${label}`)
  })

  it.each([null, 'standard', 'flex'])('hides the badge for %s even when free', serviceTier => {
    const wrapper = mount(UsageFastBadge, { props: { serviceTier, freeServiceTier: true } })
    expect(wrapper.find('[data-testid="usage-fast-badge"]').exists()).toBe(false)
  })
})
