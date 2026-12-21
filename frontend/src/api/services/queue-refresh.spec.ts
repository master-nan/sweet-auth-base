import { afterEach, describe, expect, it, vi } from 'vitest'
import { connectQueue, invalidateQueue, reminderRevision, taskRevision } from './queue-refresh'

describe('待办跨窗口刷新', () => {
  let disconnect: (() => void) | undefined
  afterEach(() => {
    disconnect?.()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    vi.useRealTimers()
  })
  it('只传递变化类型，合并外部信号，不回发，卸载后停止刷新', () => {
    vi.useFakeTimers()
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    const broadcast = { postMessage: vi.fn(), close: vi.fn(), onmessage: vi.fn() }
    vi.stubGlobal('BroadcastChannel', class { constructor() { return broadcast } })
    disconnect = connectQueue()
    const tasks = taskRevision.value
    const reminders = reminderRevision.value
    invalidateQueue('receipt')
    expect(reminderRevision.value).toBe(reminders + 1)
    expect(taskRevision.value).toBe(tasks)
    expect(broadcast.postMessage.mock.calls).toEqual([['receipt']])
    for (const data of ['receipt', 'document', 'receipt']) broadcast.onmessage({ data })
    vi.advanceTimersByTime(200)
    expect(taskRevision.value).toBe(tasks + 1)
    expect(reminderRevision.value).toBe(reminders + 2)
    expect(broadcast.postMessage).toHaveBeenCalledOnce()
    broadcast.onmessage({ data: 'document' })
    disconnect()
    disconnect = undefined
    document.dispatchEvent(new Event('visibilitychange'))
    vi.advanceTimersByTime(200)
    expect(taskRevision.value).toBe(tasks + 1)
    expect(broadcast.close).toHaveBeenCalledOnce()
  })
  it('没有广播能力时，后台不查，回前台再查', () => {
    vi.useFakeTimers()
    vi.stubGlobal('BroadcastChannel', undefined)
    const visible = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    disconnect = connectQueue()
    const tasks = taskRevision.value
    document.dispatchEvent(new Event('visibilitychange'))
    vi.advanceTimersByTime(200)
    expect(taskRevision.value).toBe(tasks)
    visible.mockReturnValue('visible')
    document.dispatchEvent(new Event('visibilitychange'))
    vi.advanceTimersByTime(200)
    expect(taskRevision.value).toBe(tasks + 1)
  })
})
