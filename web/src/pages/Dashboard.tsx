import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post } from '../api'
import { useAuth } from '../auth'
import LineCard, { STATE_META } from '../components/LineCard'
import { Badge, Button, Card, ErrorMsg, Field, Input, Loading, Modal, PageHeader, Select, Table, Td } from '../components/ui'
import { fmtDur, hhmm, useLive, useNow, type DashLine, type DashShift, type DashSnapshot, type LineDetail } from '../live'

function Stat({ label, value, sub, color }: { label: string; value: string | number; sub?: string; color?: string }) {
  return (
    <Card className="p-4">
      <div className="text-xs uppercase text-slate-500">{label}</div>
      <div className="mt-1 text-3xl font-bold tabular-nums" style={color ? { color } : undefined}>
        {value}
      </div>
      {sub && <div className="text-sm text-slate-500">{sub}</div>}
    </Card>
  )
}

export default function Dashboard() {
  const { snap: live, connected, offsetMs } = useLive()
  const now = useNow(offsetMs)
  const [hist, setHist] = useState<{ date: string; shift: number } | null>(null)
  const [detail, setDetail] = useState<DashLine | null>(null)
  const [tvKeys, setTvKeys] = useState(false)
  const { can } = useAuth()
  const histQ = useQuery({
    queryKey: ['dash-hist', hist],
    queryFn: () => get<DashSnapshot>(`/dashboard?date=${hist!.date}&shift=${hist!.shift}`),
    enabled: !!hist,
    retry: false,
  })
  const snap = hist ? histQ.data : live
  const today = new Date().toISOString().slice(0, 10)

  return (
    <div>
      <PageHeader
        title="Jonli panel"
        actions={
          <>
            <span className={'flex items-center gap-1 text-sm ' + (connected ? 'text-green-600' : 'text-amber-600')}>
              <span className={'inline-block h-2.5 w-2.5 rounded-full ' + (connected ? 'bg-green-500' : 'bg-amber-500')} />
              {connected ? 'Jonli' : 'Aloqa uzilgan, qayta ulanmoqda…'}
            </span>
            <Input type="date" className="!w-40" value={hist?.date ?? today} max={today} onChange={(e) => e.target.value && setHist({ date: e.target.value, shift: hist?.shift ?? 1 })} />
            <Select className="!w-32" value={hist?.shift ?? ''} onChange={(e) => setHist(e.target.value ? { date: hist?.date ?? today, shift: Number(e.target.value) } : null)}>
              <option value="">Hozirgi</option>
              <option value={1}>1-smena</option>
              <option value={2}>2-smena</option>
              <option value={3}>3-smena</option>
            </Select>
            {hist && (
              <Button variant="secondary" onClick={() => setHist(null)}>
                Hozirgi smenaga
              </Button>
            )}
            <Button variant="secondary" onClick={() => window.open('/tv', '_blank')}>
              TV rejim
            </Button>
            {can('dashboard', 'manage') && (
              <Button variant="secondary" onClick={() => setTvKeys(true)}>
                TV kalitlari
              </Button>
            )}
          </>
        }
      />
      {hist && histQ.isError && <div className="mb-3 rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:bg-amber-900/30 dark:text-amber-200">{(histQ.error as Error).message}</div>}
      {!snap ? (
        <Loading />
      ) : (
        <>
          <div className="mb-4 grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
            <Stat
              label="Smena"
              value={snap.shift?.name ?? '—'}
              sub={snap.shift ? `${hhmm(snap.shift.start)}–${hhmm(snap.shift.end)} · ${snap.shift.plan_date}` : 'Hozir smena vaqti emas'}
            />
            <Stat label="Chiqarilgan" value={snap.totals.fact} sub={`Reja: ${snap.totals.planned}`} />
            <Stat label="Ishlayapti" value={snap.totals.running} color={STATE_META.running.text} sub={`jami ${snap.totals.lines} liniyadan`} />
            <Stat label="To'xtagan" value={snap.totals.stopped} color={STATE_META.stopped.text} />
            <Stat label="Topshirish / smena" value={snap.totals.handover} color={STATE_META.handover.text} />
            <Stat label="To'xtalish vaqti" value={fmtDur(snap.totals.downtime_seconds)} sub="barcha liniyalar" />
          </div>
          {snap.lines.length === 0 ? (
            <Card className="p-6 text-sm text-slate-500">Faol liniyalar yo'q. "Liniyalar" sahifasida liniya qo'shing.</Card>
          ) : (
            <div className="grid gap-4" style={{ gridTemplateColumns: 'repeat(auto-fill, minmax(300px, 1fr))' }}>
              {snap.lines.map((l) => (
                <LineCard key={l.id} line={l} now={now} onClick={() => setDetail(l)} />
              ))}
            </div>
          )}
        </>
      )}
      {tvKeys && <TvKeysDialog onClose={() => setTvKeys(false)} />}
      {detail && snap?.shift && <LineDetailModal line={detail} shift={snap.shift} onClose={() => setDetail(null)} />}
    </div>
  )
}

function LineDetailModal({ line, shift, onClose }: { line: DashLine; shift: DashShift; onClose: () => void }) {
  const q = useQuery({
    queryKey: ['dash-line', line.id, shift.plan_date, shift.shift_no],
    queryFn: () => get<LineDetail>(`/dashboard/lines/${line.id}?date=${shift.plan_date}&shift=${shift.shift_no}`),
    refetchInterval: shift.current ? 10000 : false,
  })
  const d = q.data
  const total = d ? Math.max(1, Date.parse(d.effective_end) - Date.parse(d.shift.start)) : 1
  const label = (s: string) => (STATE_META[s]?.label ?? s).toLowerCase()
  return (
    <Modal title={`${line.name} — ${shift.name}`} onClose={onClose} wide>
      {!d ? (
        <Loading />
      ) : (
        <div className="space-y-5">
          <div>
            <div className="mb-1 text-sm font-semibold">Smena vaqt chizig'i</div>
            <div className="flex h-8 overflow-hidden rounded-md bg-slate-200 dark:bg-slate-800">
              {d.timeline.map((s, i) => (
                <div
                  key={i}
                  title={`${label(s.state)}${s.reason ? ' — ' + s.reason : ''}: ${hhmm(s.start)}–${hhmm(s.end)} (${fmtDur(s.seconds)})`}
                  style={{ width: (s.seconds * 1000 * 100) / total + '%', background: STATE_META[s.state]?.bar ?? '#64748b' }}
                />
              ))}
            </div>
            <div className="mt-1 flex justify-between text-xs text-slate-500">
              <span>{hhmm(d.shift.start)}</span>
              <span>{hhmm(d.effective_end)}</span>
            </div>
            <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm">
              {Object.entries(d.summary).map(([st, secs]) => (
                <span key={st} className="flex items-center gap-1">
                  <span className="inline-block h-3 w-3 rounded-sm" style={{ background: STATE_META[st]?.bar ?? '#64748b' }} />
                  {label(st)}: <b>{fmtDur(secs)}</b>
                </span>
              ))}
            </div>
          </div>

          <div className="grid gap-5 md:grid-cols-2">
            <div>
              <div className="mb-1 text-sm font-semibold">Modellar bo'yicha</div>
              <Table head={['Model', 'Reja', 'Chiqarilgan']}>
                {d.products.map((p, i) => (
                  <tr key={i}>
                    <Td>{p.product}</Td>
                    <Td>{p.planned}</Td>
                    <Td className="font-semibold">{p.count}</Td>
                  </tr>
                ))}
                {d.products.length === 0 && (
                  <tr>
                    <Td className="text-slate-500">Bu smenada reja yo'q</Td>
                  </tr>
                )}
              </Table>
            </div>
            <div>
              <div className="mb-1 text-sm font-semibold">To'xtalishlar</div>
              <Table head={['Sabab', 'Vaqt', 'Davomiyligi']}>
                {d.downtimes.map((s, i) => (
                  <tr key={i}>
                    <Td>
                      {s.reason || label(s.state)}
                      {s.kind && <span className="ml-1 text-xs text-slate-500">({s.kind === 'planned' ? 'rejali' : 'rejasiz'})</span>}
                      {s.fault && <div className="text-xs font-medium text-red-600 dark:text-red-400">⚠ {s.fault}</div>}
                      {s.resolution && <div className="text-xs text-emerald-700 dark:text-emerald-400">✔ {s.resolution}</div>}
                      {s.note && <div className="text-xs text-slate-500">{s.note}</div>}
                    </Td>
                    <Td>
                      {hhmm(s.start)}–{hhmm(s.end)}
                    </Td>
                    <Td>{fmtDur(s.seconds)}</Td>
                  </tr>
                ))}
                {d.downtimes.length === 0 && (
                  <tr>
                    <Td className="text-slate-500">To'xtalish bo'lmagan</Td>
                  </tr>
                )}
              </Table>
            </div>
          </div>

          <div>
            <div className="mb-1 text-sm font-semibold">Oxirgi labellar</div>
            <Table head={['Seriya', 'Model', 'Vaqt', 'Operator']}>
              {d.labels.map((l) => (
                <tr key={l.serial}>
                  <Td className="font-mono">{l.serial}</Td>
                  <Td>{l.product}</Td>
                  <Td>{hhmm(l.printed_at)}</Td>
                  <Td>{l.operator}</Td>
                </tr>
              ))}
              {d.labels.length === 0 && (
                <tr>
                  <Td className="text-slate-500">Label chop etilmagan</Td>
                </tr>
              )}
            </Table>
          </div>
        </div>
      )}
    </Modal>
  )
}

interface TvToken {
  id: number
  name: string
  created_at: string
  created_by: string
  last_used_at: string | null
  revoked_at: string | null
}

const fmtDT = (iso: string | null) =>
  iso ? new Date(iso).toLocaleString('uz', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false }) : '—'

/** TV uchun uzoq muddatli kalitlar: faqat jonli panelni ko'rsatadi, login talab qilmaydi, istalgan paytda bekor qilinadi. */
function TvKeysDialog({ onClose }: { onClose: () => void }) {
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [created, setCreated] = useState<{ name: string; url: string } | null>(null)
  const [error, setError] = useState<string | null>(null)
  const q = useQuery({ queryKey: ['tv-tokens'], queryFn: () => get<TvToken[]>('/dashboard/tv-tokens') })
  const create = useMutation({
    mutationFn: () => post<{ name: string; token: string }>('/dashboard/tv-tokens', { name }),
    onSuccess: (r) => {
      setCreated({ name: r.name, url: `${location.origin}/tv?key=${r.token}` })
      setName('')
      setError(null)
      qc.invalidateQueries({ queryKey: ['tv-tokens'] })
    },
    onError: (e: any) => setError(e.message),
  })
  const revoke = useMutation({
    mutationFn: (id: number) => del(`/dashboard/tv-tokens/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['tv-tokens'] }),
    onError: (e: any) => setError(e.message),
  })
  return (
    <Modal title="TV kalitlari" onClose={onClose} wide>
      <div className="space-y-4">
        <p className="text-sm text-slate-500">
          Har bir televizor uchun alohida kalit yarating: TV brauzerida havolani bir marta oching, keyin u login so'ramasdan ishlayveradi. Kalit faqat jonli panelni ko'rsatadi va istalgan paytda bekor qilinadi.
        </p>
        <form
          className="flex items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            create.mutate()
          }}
        >
          <div className="flex-1">
            <Field label="Yangi kalit nomi">
              <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Masalan: Sex TV" />
            </Field>
          </div>
          <Button type="submit" disabled={!name.trim() || create.isPending}>
            Kalit yaratish
          </Button>
        </form>
        <ErrorMsg error={error} />
        {created && (
          <div className="rounded-md border border-green-300 bg-green-50 p-3 text-sm dark:border-green-800 dark:bg-green-900/20">
            <div className="mb-1 font-semibold">"{created.name}" uchun havola (faqat hozir ko'rsatiladi, nusxa oling):</div>
            <div className="flex gap-2">
              <Input readOnly value={created.url} onFocus={(e) => e.target.select()} className="font-mono text-xs" />
              <Button variant="secondary" onClick={() => navigator.clipboard?.writeText(created.url)}>
                Nusxa
              </Button>
            </div>
          </div>
        )}
        {q.isLoading ? (
          <Loading />
        ) : (
          <Table head={['Nomi', 'Yaratilgan', 'Oxirgi ishlatilgan', 'Holat', '']}>
            {q.data?.map((t) => (
              <tr key={t.id} className={t.revoked_at ? 'opacity-60' : ''}>
                <Td className="font-medium">{t.name}</Td>
                <Td>
                  {fmtDT(t.created_at)}
                  {t.created_by && <span className="text-xs text-slate-500"> · {t.created_by}</span>}
                </Td>
                <Td>{fmtDT(t.last_used_at)}</Td>
                <Td>{t.revoked_at ? <Badge tone="red">Bekor qilingan</Badge> : <Badge tone="green">Faol</Badge>}</Td>
                <Td className="text-right">
                  {!t.revoked_at && (
                    <Button variant="ghost" onClick={() => confirm(`"${t.name}" kalitini bekor qilasizmi? Shu kalit bilan ochilgan TV ishlamay qoladi.`) && revoke.mutate(t.id)}>
                      Bekor qilish
                    </Button>
                  )}
                </Td>
              </tr>
            ))}
            {q.data?.length === 0 && (
              <tr>
                <Td className="text-slate-500">Kalitlar yo'q</Td>
              </tr>
            )}
          </Table>
        )}
      </div>
    </Modal>
  )
}
