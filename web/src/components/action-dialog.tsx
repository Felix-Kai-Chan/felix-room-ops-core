import { useEffect, useState } from 'react'
import { Crosshair, LoaderCircle } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { actionLabel, actionTargets, seatTag, type ViewerActionSpec } from '@/lib/format'
import type { View } from '@/lib/types'
import { cn, shortId } from '@/lib/utils'

interface ActionDialogProps {
  open: boolean
  spec: ViewerActionSpec | null
  view: View | null
  activeSeat: number
  onOpenChange: (open: boolean) => void
  /** Returns true when the action was accepted and the dialog should close. */
  onSubmit: (type: string, targetId: string) => Promise<boolean>
}

export function ActionDialog({ open, spec, view, activeSeat, onOpenChange, onSubmit }: ActionDialogProps) {
  const [targetId, setTargetId] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const candidates = view && spec ? actionTargets(view, activeSeat, spec) : []

  useEffect(() => {
    if (!open || !spec || !view) return
    const cands = actionTargets(view, activeSeat, spec)
    setTargetId(cands.length === 1 ? cands[0].id : '')
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, spec?.type, activeSeat])

  async function handleSubmit() {
    if (!spec || !targetId || submitting) return
    setSubmitting(true)
    try {
      const ok = await onSubmit(spec.type, targetId)
      if (ok) onOpenChange(false)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => (submitting ? undefined : onOpenChange(next))}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Crosshair className="size-4 text-zinc-400" />
            {spec ? actionLabel(spec.type) : '选择动作'}
          </DialogTitle>
          <DialogDescription>{spec?.hint ?? '选择目标玩家后提交动作。'}</DialogDescription>
        </DialogHeader>

        {candidates.length === 0 ? (
          <div className="rounded-md border border-border/80 bg-zinc-950/50 px-3 py-6 text-center text-xs text-zinc-500">
            当前没有可选目标
          </div>
        ) : (
          <div className="grid max-h-72 grid-cols-1 gap-1.5 overflow-y-auto pr-1 sm:grid-cols-2">
            {candidates.map((p) => {
              const selected = p.id === targetId
              return (
                <button
                  key={p.id}
                  type="button"
                  disabled={submitting}
                  onClick={() => setTargetId(p.id)}
                  className={cn(
                    'flex items-center justify-between gap-2 rounded-md border px-3 py-2 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring/60',
                    selected
                      ? 'border-zinc-200 bg-zinc-800 text-zinc-50'
                      : 'border-border bg-zinc-950/60 text-zinc-300 hover:border-zinc-700 hover:bg-zinc-900/60',
                  )}
                >
                  <span className="font-mono text-xs font-medium">
                    {seatTag(view?.players, p.id)}
                  </span>
                  <span className="truncate font-mono text-[10px] text-zinc-500">{shortId(p.id, 6, 4)}</span>
                </button>
              )
            })}
          </div>
        )}

        <div className="flex items-center justify-between text-[11px] text-zinc-500">
          <span>
            目标：<span className="font-mono text-zinc-300">{targetId ? seatTag(view?.players, targetId) : '未选择'}</span>
          </span>
          <span className="font-mono text-[10px] text-zinc-600">client_msg_id / Idempotency-Key 自动生成</span>
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={submitting}>
            取消
          </Button>
          <Button onClick={handleSubmit} disabled={!targetId || submitting || candidates.length === 0}>
            {submitting ? <LoaderCircle className="animate-spin" /> : <Crosshair />}
            {submitting ? '提交中…' : '提交动作'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
