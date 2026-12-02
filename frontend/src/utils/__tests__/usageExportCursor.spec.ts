import { describe, expect, it, vi } from 'vitest'
import { collectUsageForExport, forEachUsageExportPage } from '@/utils/usageExport'

const row = (id: number) => ({ id })
const signal = () => new AbortController().signal
const noop = () => {}

describe('usage cursor export', () => {
  it('traverses stable pages without a total or offset even when live rows are added', async () => {
    const fetchPage = vi.fn()
      .mockResolvedValueOnce({ items: [row(5), row(4)], page_size: 2, has_more: true, next_cursor: 'snapshot-4' })
      .mockResolvedValueOnce({ items: [row(3), row(2)], page_size: 2, has_more: true, next_cursor: 'snapshot-2' })
      .mockResolvedValueOnce({ items: [row(1)], page_size: 2, has_more: false })
    await expect(collectUsageForExport(fetchPage, signal(), noop)).resolves.toEqual([5, 4, 3, 2, 1].map(row))
    expect(fetchPage.mock.calls).toEqual([[1, 100], [1, 2, 'snapshot-4'], [1, 2, 'snapshot-2']])
  })

  it('streams pages to the existing visitor and skips in-flight entries', async () => {
    const onPage = vi.fn()
    await forEachUsageExportPage(vi.fn().mockResolvedValue({
      items: [{ id: -1, inflight: true }, row(2)], page_size: 2, has_more: false,
    }), signal(), { onPage })
    expect(onPage).toHaveBeenCalledWith([row(2)], 1, 1)
  })

  it.each([
    { items: [row(1)], has_more: true },
    { items: [], has_more: true, next_cursor: 'cursor' },
    { items: [row(0)], has_more: false },
    { items: [row(1)], has_more: false, page_size: 1001 },
  ])('rejects malformed cursor pages %j', async page => {
    await expect(collectUsageForExport(vi.fn().mockResolvedValue(page), signal(), noop)).rejects.toThrow('Invalid usage export')
  })

  it('rejects a repeated cursor instead of looping', async () => {
    const fetchPage = vi.fn()
      .mockResolvedValueOnce({ items: [row(1)], has_more: true, next_cursor: 'same' })
      .mockResolvedValueOnce({ items: [row(2)], has_more: true, next_cursor: 'same' })
    await expect(collectUsageForExport(fetchPage, signal(), noop)).rejects.toThrow('cursor did not advance')
    expect(fetchPage).toHaveBeenCalledTimes(2)
  })

  it('restarts from offset when a later rollout node returns legacy pages', async () => {
    const fetchPage = vi.fn()
      .mockResolvedValueOnce({ items: [row(1)], has_more: true, next_cursor: 'next' })
      .mockResolvedValueOnce({ items: [row(2)], total: 2, page: 1 })
      .mockResolvedValueOnce({ items: [row(1), row(2)], total: 2, page: 1, page_size: 2 })
    await expect(collectUsageForExport(fetchPage, signal(), noop)).resolves.toEqual([row(1), row(2)])
    expect(fetchPage.mock.calls).toEqual([[1, 100], [1, 100, 'next'], [1, 100]])
  })

  it('does not silently export duplicate rows', async () => {
    const fetchPage = vi.fn()
      .mockResolvedValueOnce({ items: [row(1)], has_more: true, next_cursor: 'next' })
      .mockResolvedValueOnce({ items: [row(1)], has_more: false })
      .mockResolvedValueOnce({ items: [row(1)], has_more: true, next_cursor: 'next' })
      .mockResolvedValueOnce({ items: [row(1)], has_more: false })
    await expect(collectUsageForExport(fetchPage, signal(), noop)).rejects.toThrow('Usage records changed')
  })

  it('retries the same cursor after a transient failure', async () => {
    vi.useFakeTimers()
    try {
      const fetchPage = vi.fn()
        .mockResolvedValueOnce({ items: [row(1)], has_more: true, next_cursor: 'next' })
        .mockRejectedValueOnce({ status: 503 })
        .mockResolvedValueOnce({ items: [row(2)], has_more: false })
      const pending = collectUsageForExport(fetchPage, signal(), noop)
      await vi.runAllTimersAsync()
      await expect(pending).resolves.toEqual([row(1), row(2)])
      expect(fetchPage.mock.calls).toEqual([[1, 100], [1, 100, 'next'], [1, 100, 'next']])
    } finally { vi.useRealTimers() }
  })

  it('honors cancellation before delivering another page', async () => {
    const controller = new AbortController()
    const fetchPage = vi.fn().mockImplementation(() => {
      controller.abort()
      return Promise.resolve({ items: [row(1)], has_more: false })
    })
    const onPage = vi.fn()
    await expect(forEachUsageExportPage(fetchPage, controller.signal, { onPage })).rejects.toMatchObject({ name: 'AbortError' })
    expect(onPage).not.toHaveBeenCalled()
  })
})
