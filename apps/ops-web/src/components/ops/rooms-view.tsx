import { useState } from 'react'
import { Archive, ArrowRight, Ban, Building2, LoaderCircle, Plus, RefreshCw, Save, Search } from 'lucide-react'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { SourceBadge } from '@/components/ops/SourceBadge'
import { RoomWorkbench } from '@/components/ops/room-workbench'
import type { useOpsConsole } from '@/hooks/use-ops-console'
import type { AgentRun } from '@/lib/types'
import { formatClock } from '@/lib/utils'
import { useI18n } from '@/lib/i18n'

type Ops = ReturnType<typeof useOpsConsole>

export function RoomsView({ ops, onRunCreated, query: globalQuery }: { ops: Ops; onRunCreated: (run: AgentRun) => void; query: string }) {
  const { tr } = useI18n()
  const [tokenDraft, setTokenDraft] = useState(ops.adminToken)
  const [ruleSet, setRuleSet] = useState('werewolf')
  const [creating, setCreating] = useState(false)
  const [closing, setClosing] = useState<string | null>(null)
  const [query, setQuery] = useState('')

  async function createRoom() {
    setCreating(true)
    try {
      const room = await ops.createOpsRoom(ruleSet, 12)
      toast.success(tr('Ops demo room created', 'Ops 演示房已创建'), { description: tr(`${room.room_id} · 12 seats`, `${room.room_id} · 12 个座位`) })
    } catch (err) {
      toast.error(tr('Create room failed', '创建房间失败'), { description: err instanceof Error ? err.message : String(err) })
    } finally {
      setCreating(false)
    }
  }

  async function forceClose(roomId: string) {
    if (!window.confirm(tr(`Force close ${roomId}? This requires ADMIN_TOKEN and leaves a backend audit log.`, `强制关闭 ${roomId}？该操作需要 ADMIN_TOKEN，并会留下后端审计日志。`))) return
    setClosing(roomId)
    try {
      await ops.forceClose(roomId)
      toast.success(tr('Room force closed', '房间已强制关闭'), { description: roomId })
      await ops.refreshRooms()
      if (ops.selectedRoomId === roomId) ops.selectRoom(null)
    } catch (err) {
      toast.error(tr('Force close failed', '强制关房失败'), { description: err instanceof Error ? err.message : String(err) })
    } finally {
      setClosing(null)
    }
  }

  if (ops.selectedRoom) {
    return <RoomWorkbench room={ops.selectedRoom} ops={ops} onBack={() => ops.selectRoom(null)} onRunCreated={onRunCreated} />
  }

  const filtered = ops.rooms.filter((room) => {
    const q = `${globalQuery} ${query}`.trim().toLowerCase()
    if (!q) return true
    return room.room_id.toLowerCase().includes(q) || room.rule_set.toLowerCase().includes(q) || room.phase.toLowerCase().includes(q)
  })

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <div className="flex items-center gap-2"><h1 className="text-lg font-semibold tracking-tight text-zinc-100">{tr('Rooms', '房间')}</h1><SourceBadge source="live" /></div>
          <p className="mt-1 text-xs text-zinc-500">{tr('Multi-room Control Plane · owner / fencing_token not exposed by backend, shown as MOCK', '多房间 Control Plane · owner / fencing_token 来自后端 /admin/rooms')}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex items-center gap-1 rounded border border-zinc-800 bg-zinc-950 px-2">
            <Search className="size-3 text-zinc-600" />
            <Input value={query} onChange={(e) => setQuery(e.target.value)} placeholder={tr('room_id / ruleset / phase', '房间 ID / 规则集 / 阶段')} className="h-7 w-48 border-0 bg-transparent px-1 font-mono text-[11px]" />
          </div>
          <Button size="sm" variant="outline" onClick={() => void ops.refreshRooms()} disabled={ops.refreshing}><RefreshCw className={ops.refreshing ? 'animate-spin' : ''} /> {tr('Refresh', '刷新')}</Button>
        </div>
      </div>

      <Card className="gap-0 p-0">
        <div className="flex flex-wrap items-center gap-2 border-b border-zinc-800/80 px-4 py-3">
          <span className="font-mono text-[10px] uppercase tracking-[.14em] text-zinc-500">ADMIN_TOKEN</span>
          <Input value={tokenDraft} onChange={(e) => setTokenDraft(e.target.value)} placeholder={tr('X-Admin-Token (blank in local demo)', 'X-Admin-Token（本地为空可留空）')} className="h-7 w-64 font-mono text-[11px]" />
          <Button size="xs" variant="outline" onClick={() => ops.setAdminToken(tokenDraft)}><Save /> {tr('Save', '保存')}</Button>
          <span className="mx-2 h-5 w-px bg-zinc-800" />
          <select value={ruleSet} onChange={(e) => setRuleSet(e.target.value)} className="h-7 rounded border border-zinc-800 bg-zinc-950 px-2 font-mono text-[11px] text-zinc-300">
            <option value="werewolf">{tr('werewolf', '狼人杀')}</option>
            <option value="killer3">{tr('killer3', '杀手 3.0')}</option>
          </select>
          <Button size="xs" onClick={() => void createRoom()} disabled={creating}>{creating ? <LoaderCircle className="animate-spin" /> : <Plus />} {tr('Ops demo room', 'Ops 演示房')}</Button>
          {ops.roomsError && <span className="ml-auto text-[10px] text-red-400">{ops.roomsError}</span>}
        </div>

        <div className="overflow-x-auto">
          <table className="w-full min-w-[980px] text-left">
            <thead className="border-b border-zinc-800/70 bg-zinc-900/30 font-mono text-[9px] uppercase tracking-[.14em] text-zinc-500">
              <tr>
                <th className="px-4 py-2.5">{tr('Room', '房间')}</th>
                <th className="px-3 py-2.5">{tr('RuleSet', '规则集')}</th>
                <th className="px-3 py-2.5">{tr('State', '状态')}</th>
                <th className="px-3 py-2.5">{tr('Seats', '座位')}</th>
                <th className="px-3 py-2.5">{tr('Owner', '房主')}</th>
                <th className="px-3 py-2.5">{tr('Fencing token', 'Fencing token')}</th>
                <th className="px-3 py-2.5">Seq</th>
                <th className="px-3 py-2.5">{tr('Updated', '更新时间')}</th>
                <th className="px-4 py-2.5 text-right">{tr('Ops', '操作')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-zinc-800/60">
              {filtered.map((room) => (
                <tr key={room.room_id} className="group hover:bg-zinc-900/45">
                  <td className="px-4 py-3">
                    <button type="button" onClick={() => ops.selectRoom(room.room_id)} className="flex items-center gap-2 font-mono text-[11px] text-zinc-200 hover:text-white">
                      <Building2 className="size-3.5 text-zinc-600" /> {room.room_id}
                    </button>
                  </td>
                  <td className="px-3 py-3"><Badge variant="outline" className="font-mono text-[9px]">{room.rule_set}</Badge></td>
                  <td className="px-3 py-3"><Badge variant={room.finished ? 'muted' : 'success'}>{room.finished ? tr('finished', '已结束') : tr('active', '进行中')}</Badge><span className="ml-2 font-mono text-[9px] text-zinc-500">R{room.round} · {room.phase}</span></td>
                  <td className="px-3 py-3 font-mono text-[10px] text-zinc-400">{room.players.filter((p) => p.alive).length}/{room.players.length}</td>
                  <td className="px-3 py-3"><div className="flex items-center gap-1"><span className="max-w-[120px] truncate font-mono text-[10px] text-zinc-300">{room.owner ?? '—'}</span><Badge variant={room.owner ? 'success' : 'warning'}>{room.owner ? 'LIVE' : 'MOCK'}</Badge></div></td>
                  <td className="px-3 py-3"><div className="flex items-center gap-1"><span className="font-mono text-[10px] text-zinc-400">{room.fencing_token ?? '—'}</span><Badge variant={room.fencing_token !== undefined ? 'success' : 'warning'}>{room.fencing_token !== undefined ? 'LIVE' : 'MOCK'}</Badge></div></td>
                  <td className="px-3 py-3"><div className="flex items-center gap-1"><span className="font-mono text-[11px] text-zinc-300">{room.latest_seq}</span><Badge variant="success">LIVE</Badge></div></td>
                  <td className="px-3 py-3 font-mono text-[9px] text-zinc-500">{formatClock(room.updated_at)}</td>
                  <td className="px-4 py-3 text-right">
                    <div className="flex justify-end gap-1">
                      <Button size="xs" variant="ghost" onClick={() => ops.selectRoom(room.room_id)}>{tr('Open', '进入')} <ArrowRight /></Button>
                      <Button size="xs" variant="ghost" onClick={() => void forceClose(room.room_id)} disabled={closing === room.room_id} className="text-red-400 hover:text-red-300" title={tr('Force close room', '强制关闭房间')} aria-label={tr('Force close room', '强制关闭房间')}>
                        {closing === room.room_id ? <LoaderCircle className="animate-spin" /> : <Ban />}
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
              {filtered.length === 0 && <tr><td colSpan={9} className="px-4 py-12 text-center text-xs text-zinc-500"><Archive className="mx-auto mb-2 size-4" /> {tr('No rooms. Check ADMIN_TOKEN or the backend connection.', '没有房间。检查 ADMIN_TOKEN 或后端连接。')}</td></tr>}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  )
}
