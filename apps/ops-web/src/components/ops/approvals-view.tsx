import { useEffect, useMemo, useState } from 'react'
import { AlertTriangle, Check, FileDiff, LoaderCircle, ScrollText, ShieldAlert, X } from 'lucide-react'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ScrollArea } from '@/components/ui/scroll-area'
import { SourceBadge } from '@/components/ops/SourceBadge'
import type { useOpsConsole } from '@/hooks/use-ops-console'
import type { AgentRun } from '@/lib/types'
import { cn, formatClock } from '@/lib/utils'
import { useI18n } from '@/lib/i18n'

type Ops = ReturnType<typeof useOpsConsole>

function diffFor(run: AgentRun): { kind: 'ctx' | 'del' | 'add'; text: string }[] {
  const draft = run.draft
  if (!draft) return [{ kind: 'ctx', text: 'no draft payload' }]
  if (draft.config_changes?.length) {
    return draft.config_changes.flatMap((change) => [
      { kind: 'ctx' as const, text: `${change.key}` },
      { kind: 'del' as const, text: `- ${change.key}: ${change.from ?? '(unset)'}` },
      { kind: 'add' as const, text: `+ ${change.key}: ${change.to}` },
      ...(change.why ? [{ kind: 'ctx' as const, text: `  reason: ${change.why}` }] : []),
    ])
  }
  if (draft.action) {
    return [
      { kind: 'ctx', text: `actor_id: ${draft.action.actor_id}` },
      { kind: 'add', text: `+ type: ${draft.action.type}` },
      { kind: 'add', text: `+ target_id: ${draft.action.target_id ?? '(none)'}` },
    ]
  }
  return [{ kind: 'ctx', text: draft.summary }]
}

function isStaleError(err: unknown): boolean {
  const text = err instanceof Error ? `${err.name} ${err.message}` : String(err)
  return /stale|expired|room changed|已经过期|已陈旧/i.test(text)
}

export function ApprovalsView({ ops, query }: { ops: Ops; query: string }) {
  const { tr } = useI18n()
  const [busy, setBusy] = useState<string | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [roomId, setRoomId] = useState(ops.selectedRoomId ?? ops.rooms[0]?.room_id ?? '')

  useEffect(() => {
    if (!roomId && ops.rooms[0]) setRoomId(ops.rooms[0].room_id)
  }, [ops.rooms, roomId])

  const refreshAudit = ops.refreshAudit
  useEffect(() => {
    if (roomId) void refreshAudit(roomId)
  }, [refreshAudit, roomId])

  const pending = useMemo(() => {
    const q = query.trim().toLowerCase()
    return ops.pendingRuns.filter((run) => !q || [run.id, run.room_id, run.scenario, run.draft?.summary ?? ''].join(' ').toLowerCase().includes(q))
  }, [ops.pendingRuns, query])

  async function decide(run: AgentRun, kind: 'approve' | 'reject') {
    if (busy) return
    setBusy(run.id)
    setErrors((prev) => ({ ...prev, [run.id]: '' }))
    try {
      const updated = await ops.decideRun(run, {
        kind,
        note: kind === 'approve' ? 'approved from Ops Control Plane' : 'rejected from Ops Control Plane',
      })
      toast.success(kind === 'approve' ? tr('Draft approved', '草案已批准') : tr('Draft rejected', '草案已拒绝'), { description: updated.status === 'stale' ? tr('stale blocked: nothing written', 'stale 拦截：未写入') : updated.status })
    } catch (err) {
      const message = isStaleError(err) ? tr('STALE: room version changed; draft blocked. Re-run the Agent.', 'STALE：房间版本已变化，草案被拦截，请重新运行 Agent。') : err instanceof Error ? err.message : String(err)
      setErrors((prev) => ({ ...prev, [run.id]: message }))
      toast.error(isStaleError(err) ? tr('Stale draft blocked', 'Stale draft 已拦截') : tr('Decision failed', '审批失败'), { description: message })
    } finally {
      setBusy(null)
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <div className="flex items-center gap-2"><h1 className="text-lg font-semibold tracking-tight text-zinc-100">{tr('Approvals', '审批')}</h1><SourceBadge source="live" /></div>
          <p className="mt-1 text-xs text-zinc-500">{tr('Central approval · dry-run diff / player action / stale guard / room audit ledger', '集中审批 · dry-run diff / 玩家动作 / stale 拦截 / 房间审计账本')}</p>
        </div>
        <div className="flex items-center gap-2">
          <span className="font-mono text-[9px] uppercase tracking-[.14em] text-zinc-500">{tr('Audit room', '审计房间')}</span>
          <select value={roomId} onChange={(e) => setRoomId(e.target.value)} className="h-7 max-w-64 rounded border border-zinc-800 bg-zinc-950 px-2 font-mono text-[10px] text-zinc-300">
            {ops.rooms.map((room) => <option key={room.room_id} value={room.room_id}>{room.room_id}</option>)}
          </select>
        </div>
      </div>

      <div className="grid gap-3 xl:grid-cols-[minmax(0,1fr)_420px]">
        <div className="flex flex-col gap-3">
          {pending.length === 0 && (
            <Card className="items-center gap-2 px-6 py-16 text-center">
              <ShieldAlert className="size-5 text-zinc-600" />
              <div className="text-xs text-zinc-400">{tr('No pending drafts.', '没有待审批草案。')}</div>
              <div className="text-[10px] text-zinc-600">{tr('Trigger an Ops / Delegate Run from Agent Runs or Room Workbench and its Draft will appear here.', '在 Agent Runs 或 Room Workbench 触发 Ops / Delegate Run 后，Draft 会进入这里。')}</div>
            </Card>
          )}
          {pending.map((run) => {
            const diff = diffFor(run)
            const error = errors[run.id]
            return (
              <Card key={run.id} className="gap-0 overflow-hidden p-0">
                <div className="flex flex-wrap items-center gap-2 border-b border-zinc-800/80 px-4 py-3">
                  <div className="flex min-w-0 flex-1 items-center gap-2">
                    <FileDiff className="size-4 shrink-0 text-zinc-500" />
                    <span className="truncate font-mono text-[11px] text-zinc-200">{run.id}</span>
                    <Badge variant="warning" className="font-mono text-[9px]">{run.scenario}</Badge>
                    <SourceBadge source={(run.degraded || (run.usage.attempts === 0 && run.usage.total_tokens === 0)) ? 'fallback' : 'live'} />
                  </div>
                  <span className="font-mono text-[9px] text-zinc-600">{run.room_id} · seq {run.room_version.latest_seq}</span>
                </div>
                <div className="px-4 py-3">
                  <div className="text-xs text-zinc-200">{run.draft?.summary ?? tr('No summary provided', '未提供摘要')}</div>
                  {run.draft?.reason && <div className="mt-1 text-[10px] text-zinc-500">{run.draft.reason}</div>}
                  <div className="mt-3 overflow-hidden rounded border border-zinc-800 bg-zinc-950/70">
                    {diff.map((line, index) => (
                      <div key={`${run.id}-${index}`} className={cn('whitespace-pre-wrap border-l-2 px-3 py-1 font-mono text-[10px] leading-5', line.kind === 'add' ? 'border-emerald-500/50 bg-emerald-500/5 text-emerald-300' : line.kind === 'del' ? 'border-red-500/50 bg-red-500/5 text-red-300' : 'border-transparent text-zinc-500')}>
                        {line.text}
                      </div>
                    ))}
                  </div>
                  {error && <div className="mt-2 flex items-start gap-1.5 rounded border border-red-500/25 bg-red-500/5 px-2.5 py-2 text-[10px] text-red-300"><AlertTriangle className="mt-0.5 size-3 shrink-0" /> {error}</div>}
                  <div className="mt-3 flex flex-wrap items-center gap-2">
                    <Button size="sm" onClick={() => void decide(run, 'approve')} disabled={busy === run.id}>{busy === run.id ? <LoaderCircle className="animate-spin" /> : <Check />} {tr('Approve', '批准')}</Button>
                    <Button size="sm" variant="outline" onClick={() => void decide(run, 'reject')} disabled={busy === run.id}><X /> {tr('Reject', '拒绝')}</Button>
                    <span className="ml-auto font-mono text-[9px] text-zinc-600">{tr('expires', '过期')} {run.expires_at ? formatClock(run.expires_at) : '—'} · {tr('confidence', '置信度')} {run.draft?.confidence ?? '—'}</span>
                  </div>
                </div>
              </Card>
            )
          })}
        </div>

        <Card className="min-h-0 gap-0 p-0">
          <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-3">
            <div className="flex items-center gap-2 text-xs font-medium text-zinc-200"><ScrollText className="size-3.5 text-zinc-500" /> {tr('Audit ledger', '审计账本')}</div>
            <span className="font-mono text-[9px] text-zinc-600">{ops.audit.length} {tr('rows', '条')}</span>
          </div>
          <ScrollArea className="h-[560px]">
            <div className="divide-y divide-zinc-800/60">
              {ops.audit.length === 0 && <div className="px-4 py-12 text-center text-xs text-zinc-500">{tr('No agent audit entries for this room yet.', '当前房间还没有 Agent 审计记录。')}</div>}
              {ops.audit.map((entry) => (
                <div key={entry.id} className="px-4 py-3">
                  <div className="flex items-center gap-2">
                    <Badge variant={entry.action === 'executed' ? 'success' : entry.action === 'rejected' ? 'destructive' : 'info'} className="font-mono text-[9px]">{entry.action}</Badge>
                    <span className="truncate font-mono text-[10px] text-zinc-400">{entry.scenario}</span>
                    <span className="ml-auto font-mono text-[9px] text-zinc-600">{formatClock(entry.at)}</span>
                  </div>
                  <div className="mt-1 truncate text-[10px] text-zinc-400">{entry.summary ?? entry.note ?? entry.run_id}</div>
                  <div className="mt-0.5 font-mono text-[9px] text-zinc-600">{entry.actor_id} → {entry.viewer_id} · {entry.run_id}</div>
                </div>
              ))}
            </div>
          </ScrollArea>
        </Card>
      </div>
    </div>
  )
}
