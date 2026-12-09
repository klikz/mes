import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, put } from '../api'
import { useAuth } from '../auth'
import { Badge, Button, Card, Checkbox, ErrorMsg, Loading, Modal, PageHeader, Select, Table, Td } from '../components/ui'

interface Status {
  bot: { token_set: boolean; bot: string; poll_ok: string; poll_error: string }
  types: { key: string; label: string; when: string }[]
  pending: number
}
interface Chat {
  id: number
  chat_id: number
  kind: string
  title: string
  username: string
  status: 'pending' | 'active' | 'blocked' | 'removed'
  added_by: string
  created_at: string
  last_sent_at: string | null
  last_error: string
  types: string[]
  queued: number
}
interface OutboxItem {
  id: number
  chat: string
  report_type: string
  status: string
  attempts: number
  created_at: string
  sent_at: string | null
  next_attempt: string
  error: string
  preview: string
}

const STATUS: Record<string, { label: string; tone: 'gray' | 'green' | 'red' | 'amber' }> = {
  pending: { label: 'Tasdiqlanmagan', tone: 'amber' },
  active: { label: 'Faol', tone: 'green' },
  blocked: { label: 'Bloklangan', tone: 'red' },
  removed: { label: 'Chiqarilgan', tone: 'gray' },
}
const KIND: Record<string, string> = { private: 'Shaxsiy chat', group: 'Guruh', supergroup: 'Guruh' }

const fmt = (iso: string | null) =>
  iso ? new Date(iso).toLocaleString('uz', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false }) : '—'

export default function Telegram() {
  const { can } = useAuth()
  const manage = can('telegram', 'manage')
  const qc = useQueryClient()
  const [editing, setEditing] = useState<Chat | null>(null)
  const [outStatus, setOutStatus] = useState('')
  const [msg, setMsg] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const status = useQuery({ queryKey: ['tg-status'], queryFn: () => get<Status>('/telegram/status'), refetchInterval: 10000 })
  const chats = useQuery({ queryKey: ['tg-chats'], queryFn: () => get<Chat[]>('/telegram/chats'), refetchInterval: 10000 })
  const outbox = useQuery({ queryKey: ['tg-outbox', outStatus], queryFn: () => get<OutboxItem[]>(`/telegram/outbox?status=${outStatus}`), refetchInterval: 10000 })

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['tg-chats'] })
    qc.invalidateQueries({ queryKey: ['tg-status'] })
    qc.invalidateQueries({ queryKey: ['tg-outbox'] })
  }
  const update = useMutation({
    mutationFn: (v: { id: number; status?: string; types?: string[] }) => put(`/telegram/chats/${v.id}`, { status: v.status, types: v.types }),
    onSuccess: () => {
      setEditing(null)
      refresh()
    },
    onError: (e: any) => setError(e.message),
  })
  const test = useMutation({
    mutationFn: (id: number) => post(`/telegram/chats/${id}/test`),
    onSuccess: () => {
      setMsg("Test xabar navbatga qo'yildi")
      refresh()
    },
    onError: (e: any) => setError(e.message),
  })
  const remove = useMutation({ mutationFn: (id: number) => del(`/telegram/chats/${id}`), onSuccess: refresh, onError: (e: any) => setError(e.message) })

  if (status.isLoading || !status.data) return <Loading />
  const st = status.data
  const typeLabel = (k: string) => st.types.find((t) => t.key === k)?.label ?? k

  return (
    <div>
      <PageHeader title="Telegram" />
      {error && <div className="mb-3"><ErrorMsg error={error} /></div>}
      {msg && <div className="mb-3 rounded-md bg-green-50 px-3 py-2 text-sm text-green-700 dark:bg-green-900/30 dark:text-green-300">{msg}</div>}

      <Card className="mb-4 p-4 text-sm">
        {!st.bot.token_set ? (
          <div className="text-amber-700 dark:text-amber-300">
            Bot tokeni serverda belgilanmagan: <code>.env</code> faylida <code>TELEGRAM_BOT_TOKEN</code> ni to'ldirib, serverni qayta ishga tushiring.
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-x-8 gap-y-1">
            <span>
              Bot: <b>{st.bot.bot ? '@' + st.bot.bot : '…'}</b>
            </span>
            <span>
              Aloqa:{' '}
              {st.bot.poll_error ? <Badge tone="red">Xato</Badge> : st.bot.poll_ok && st.bot.poll_ok > '2000' ? <Badge tone="green">Ishlayapti</Badge> : <Badge>Kutilmoqda</Badge>}
            </span>
            {st.bot.poll_error && <span className="text-red-600">{st.bot.poll_error}</span>}
            {st.pending > 0 && <span className="font-semibold text-amber-600">Tasdiqlanmagan chatlar: {st.pending}</span>}
          </div>
        )}
        <div className="mt-2 text-slate-500">
          Botni guruhga qo'shing yoki botga shaxsiy chatda <code>/start</code> yozing: chat bu yerda "Tasdiqlanmagan" holatda paydo bo'ladi. Admin faollashtirmaguncha hech narsa yuborilmaydi.
        </div>
      </Card>

      <Table head={['Chat', 'Tur', 'Holat', 'Hisobot turlari', 'Oxirgi xabar', 'Navbatda', '']}>
        {chats.data?.map((c) => (
          <tr key={c.id}>
            <Td>
              <div className="font-medium">{c.title || '(nomsiz)'}</div>
              <div className="text-xs text-slate-500">
                {c.username && '@' + c.username + ' · '}qo'shgan: {c.added_by || '—'} · {fmt(c.created_at)}
              </div>
              {c.last_error && <div className="max-w-xs truncate text-xs text-red-600" title={c.last_error}>{c.last_error}</div>}
            </Td>
            <Td>{KIND[c.kind] ?? c.kind}</Td>
            <Td>
              <Badge tone={STATUS[c.status].tone}>{STATUS[c.status].label}</Badge>
            </Td>
            <Td className="max-w-xs">
              {c.types.length === 0 ? <span className="text-slate-400">tanlanmagan</span> : <span className="text-xs">{c.types.map(typeLabel).join(', ')}</span>}
            </Td>
            <Td>{fmt(c.last_sent_at)}</Td>
            <Td>{c.queued || ''}</Td>
            <Td className="text-right">
              {manage && (
                <div className="flex justify-end gap-1">
                  {(c.status === 'pending' || c.status === 'active') && (
                    <>
                      <Button variant="secondary" onClick={() => { setError(null); setEditing(c) }}>
                        Sozlash
                      </Button>
                      <Button variant={c.status === 'active' ? 'ghost' : 'primary'} onClick={() => update.mutate({ id: c.id, status: c.status === 'active' ? 'pending' : 'active' })}>
                        {c.status === 'active' ? "To'xtatish" : 'Faollashtirish'}
                      </Button>
                    </>
                  )}
                  {c.status === 'active' && (
                    <Button variant="ghost" onClick={() => { setError(null); setMsg(null); test.mutate(c.id) }}>
                      Test
                    </Button>
                  )}
                  <Button variant="ghost" onClick={() => confirm(`"${c.title}" chatini ro'yxatdan olib tashlaysizmi?`) && remove.mutate(c.id)}>
                    O'chirish
                  </Button>
                </div>
              )}
            </Td>
          </tr>
        ))}
        {chats.data?.length === 0 && (
          <tr>
            <Td className="text-slate-500">Hozircha chat yo'q</Td>
          </tr>
        )}
      </Table>

      <div className="mb-2 mt-6 flex items-center justify-between">
        <h2 className="font-semibold">Xabarlar navbati (oxirgi 100)</h2>
        <Select className="!w-44" value={outStatus} onChange={(e) => setOutStatus(e.target.value)}>
          <option value="">Hammasi</option>
          <option value="queued">Navbatda</option>
          <option value="sent">Yuborilgan</option>
          <option value="failed">Xato</option>
        </Select>
      </div>
      <Table head={['Vaqt', 'Chat', 'Tur', 'Holat', 'Urinish', 'Matn / xato']}>
        {outbox.data?.map((o) => (
          <tr key={o.id}>
            <Td className="whitespace-nowrap">{fmt(o.created_at)}</Td>
            <Td>{o.chat}</Td>
            <Td>{o.report_type === 'test' ? 'Test' : typeLabel(o.report_type)}</Td>
            <Td>
              <Badge tone={o.status === 'sent' ? 'green' : o.status === 'failed' ? 'red' : 'amber'}>{o.status === 'sent' ? 'Yuborilgan' : o.status === 'failed' ? 'Xato' : 'Navbatda'}</Badge>
            </Td>
            <Td>{o.attempts}</Td>
            <Td className="max-w-md truncate text-xs text-slate-500" >
              {o.error ? <span className="text-red-600">{o.error}</span> : o.preview.replace(/\n/g, ' · ')}
            </Td>
          </tr>
        ))}
        {outbox.data?.length === 0 && (
          <tr>
            <Td className="text-slate-500">Navbat bo'sh</Td>
          </tr>
        )}
      </Table>

      {editing && (
        <TypesDialog
          chat={editing}
          types={st.types}
          busy={update.isPending}
          onClose={() => setEditing(null)}
          onSave={(types) => update.mutate({ id: editing.id, types })}
        />
      )}
    </div>
  )
}

function TypesDialog({ chat, types, busy, onClose, onSave }: { chat: Chat; types: Status['types']; busy: boolean; onClose: () => void; onSave: (t: string[]) => void }) {
  const [sel, setSel] = useState<string[]>(chat.types)
  return (
    <Modal title={`Hisobot turlari: ${chat.title}`} onClose={onClose}>
      <div className="space-y-3">
        <p className="text-sm text-slate-500">Tanlangan turlar shu chatga yuboriladi. Har tur barcha liniyalarni qamrab oladi. Yangi tur qo'shilgach, faqat shundan keyingi hodisalar yuboriladi.</p>
        {types.map((t) => (
          <div key={t.key}>
            <Checkbox label={<span className="font-medium">{t.label}</span>} checked={sel.includes(t.key)} onChange={(v) => setSel(v ? [...sel, t.key] : sel.filter((x) => x !== t.key))} />
            <div className="ml-6 text-xs text-slate-500">{t.when}</div>
          </div>
        ))}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Bekor qilish
          </Button>
          <Button disabled={busy} onClick={() => onSave(sel)}>
            Saqlash
          </Button>
        </div>
      </div>
    </Modal>
  )
}
