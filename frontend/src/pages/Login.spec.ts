import { createPinia } from 'pinia'
import type * as Quasar from 'quasar'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import Login from './Login.vue'
import LoginPanel from '@/components/Login/LoginPanel.vue'

const login = vi.hoisted(() => vi.fn())
vi.mock('@/api/services/basic', () => ({ useBasicApi: () => ({ login }) }))
vi.mock('@/stores/user', () => ({ useUserStore: () => ({}) }))
vi.mock('@/components/Login/use-login-lottie', () => ({ useLoginLottie: vi.fn() }))
vi.mock('vue-router', () => ({ useRouter: () => ({}) }))
vi.mock('quasar', async (original) => ({
  ...(await original<typeof Quasar>()),
  useQuasar: () => ({ screen: { gt: { sm: false } }, dark: { isActive: false } }),
}))

describe('password login feedback', () => {
  const locked = '登录失败次数过多，已临时锁定，请在 3 分钟 12 秒后重试'
  it.each([
    [new Error(locked), locked],
    [{ response: { data: { error_message: '认证失败' } } }, '认证失败'],
    [null, '登录失败，请重试'],
  ])('passes the rejection message to the login form', async (error, expected) => {
    login.mockRejectedValueOnce(error)
    const wrapper = shallowMount(Login, {
      global: {
        plugins: [createPinia()],
        stubs: {
          QBtn: true, QTooltip: true, QMenu: true, QList: true,
          QItem: true, QItemSection: true, QIcon: true,
        },
        directives: { ClosePopup: {} },
      },
    })
    const panel = wrapper.getComponent(LoginPanel)
    panel.vm.$emit('onLoginClick')
    await flushPromises()
    expect(panel.props('message')).toBe(expected)
    wrapper.unmount()
  })
})
