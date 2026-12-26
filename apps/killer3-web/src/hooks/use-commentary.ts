import { useCallback, useEffect, useRef, useState } from 'react'

import * as api from '@/lib/api'
import type { AgentRun } from '@/lib/types'

export interface CommentaryEntry {
  id: string
  seq: number
  text: string
  reason?: string
  at: string
  confidence?: number
}

function toEntry(run: AgentRun): CommentaryEntry | null {
  const raw = run.draft?.summary?.trim()
  if (!raw) return null
  const text = raw.replace(/^说书人旁白：/, '笔录现场：')
  return {
    id: run.id,
    seq: run.room_version?.latest_seq ?? 0,
    text,
    reason: run.draft?.reason && !run.draft.reason.includes('event_counts=') ? run.draft.reason.replace(/^只读旁白/, '只读笔录') : undefined,
    at: run.created_at,
    confidence: run.draft?.confidence,
  }
}

export function useCommentary(token: string | null, roomId: string | null, cursorSeq: number) {
  const [entries, setEntries] = useState<CommentaryEntry[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const seenRef = useRef(new Set<string>())
  const lastRunRef = useRef(0)
  const lastCommentSeqRef = useRef(0)
  const cursorRef = useRef(cursorSeq)
  cursorRef.current = cursorSeq
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  const append = useCallback((runs: AgentRun[]) => {
    setEntries((prev) => {
      const merged = [...prev]
      for (const run of runs) {
        if (seenRef.current.has(run.id)) continue
        const entry = toEntry(run)
        if (!entry) continue
        seenRef.current.add(run.id)
        merged.push(entry)
      }
      return merged.sort((a, b) => (a.seq === b.seq ? a.at.localeCompare(b.at) : a.seq - b.seq))
    })
  }, [])

  const loadHistory = useCallback(async () => {
    if (!token || !roomId) return
    try {
      const runs = await api.listAgentRuns(token, roomId, 500)
      append(runs.filter((r) => r.scenario === 'commentary'))
    } catch {
      // Commentary is optional decoration; room play must keep working.
    }
  }, [append, token, roomId])

  const refresh = useCallback(async () => {
    if (!token || !roomId || loading) return
    setLoading(true)
    setError(null)
    try {
      const run = await api.createAgentRun(token, roomId, { scenario: 'commentary' })
      lastRunRef.current = Date.now()
      lastCommentSeqRef.current = cursorRef.current
      append([run])
    } catch (err) {
      setError(api.describeApiError(err))
    } finally {
      setLoading(false)
    }
  }, [append, loading, token, roomId])

  useEffect(() => {
    setEntries([])
    seenRef.current = new Set()
    void loadHistory()
  }, [loadHistory])

  useEffect(() => {
    if (!token || !roomId) return
    if (timerRef.current) clearTimeout(timerRef.current)
    // Fixed cadence: one narration per new public-event batch, at most
    // roughly once every 4.5 seconds.
    if (cursorSeq <= lastCommentSeqRef.current) return
    const delay = Math.max(1200, 4500 - (Date.now() - lastRunRef.current))
    timerRef.current = setTimeout(() => {
      if (Date.now() - lastRunRef.current >= 4500) void refresh()
    }, delay)
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current)
    }
  }, [cursorSeq, refresh, token, roomId])

  return { entries, loading, error, refresh, reload: loadHistory }
}
