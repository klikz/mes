import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { download, get, post, put, type PlanMonth } from '../api'
import { useAuth } from '../auth'
import ImportDialog from '../components/ImportDialog'
import { Button, Card, Checkbox, Input, Loading, Modal, PageHeader, Select } from '../components/ui'

interface PlanImportResult {
  errors: { row: number; col?: string; error: string }[]
  created: number
  updated: number
  deleted: number
  applied: boolean
}

const WEEKDAYS = ['Yak', 'Dush', 'Sesh', 'Chor', 'Pay', 'Jum', 'Shan']

function thisMonth() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
}
function shiftMonth(m: string, delta: number) {
  const [y, mo] = m.split('-').map(Number)
  const d = new Date(y, mo - 1 + delta, 1)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
}

export default function Plans() {
  const { can } = useAuth()
  const manage = can('plans', 'manage')
  const canLock = can('plans.lock', 'manage')
  const qc = useQueryClient()
  const lines = useQuery({ queryKey: ['meta-lines'], queryFn: () => get<{ id: number; code: string; name: string }[]>('/meta/lines') })
  const [lineId, setLineId] = useState<number | null>(null)
  const [month, setMonth] = useState(thisMonth())
  const [extra, setExtra] = useState<{ id: number; prefix: string; name: string }[]>([])
  const [adding, setAdding] = useState(false)
  const [importing, setImporting] = useState(false)
  const [withFacts, setWithFacts] = useState(true)

  useEffect(() => {
    if (lineId === null && lines.data?.length) setLineId(lines.data[0].id)
  }, [lines.data, lineId])
  useEffect(() => setExtra([]), [lineId, month])

  const key = ['plan-month', lineId, month]
  const q = useQuery({ queryKey: key, queryFn: () => get<PlanMonth>(`/plans/month?line_id=${lineId}&month=${month}`), enabled: lineId !== null })
  const refresh = () => qc.invalidateQueries({ queryKey: ['plan-month'] })

  const items = useMemo(() => {
    const m = new Map<string, NonNullable<typeof q.data>['items'][number]>()
    q.data?.items.forEach((i) => m.set(`${i.date}|${i.shift_no}|${i.product_id}`, i))
    return m
  }, [q.data])

  const rows = useMemo(() => {
    const base = q.data?.products ?? []
    const ids = new Set(base.map((p) => p.id))
    return [...base, ...extra.filter((e) => !ids.has(e.id)).map((e) => ({ ...e, allow_overplan: false }))]
  }, [q.data, extra])

  const saveCell = useMutation({
    mutationFn: (v: { date: string; shift_no: number; product_id: number; planned_qty: number }) => put('/plans/cell', { line_id: lineId, ...v }),
    onSuccess: refresh,
    onError: (e: any) => {
      alert(e.message)
      refresh()
    },
  })
  const overplan = useMutation({
    mutationFn: (v: { product_id: number; allow_overplan: boolean }) => put('/plans/overplan', { line_id: lineId, month, ...v }),
    onSuccess: refresh,
    onError: (e: any) => alert(e.message),
  })
  const lock = useMutation({
    mutationFn: (v: { from: string; to: string; action: 'lock' | 'unlock' }) => post('/plans/lock', { line_id: lineId, ...v }),
    onSuccess: refresh,
    onError: (e: any) => alert(e.message),
  })

  const days = q.data?.days ?? []
  const shiftCount = (d: (typeof days)[number]) => d.shifts.length
  const lastDate = days.length ? days[days.length - 1].date : ''
  const firstDate = days.length ? days[0].date : ''

  return (
    <div>
      <PageHeader
        title="Reja"
        actions={
          <>
            <Select className="!w-48" value={lineId ?? ''} onChange={(e) => setLineId(Number(e.target.value))}>
              {lines.data?.map((l) => (
                <option key={l.id} value={l.id}>
                  {l.code} — {l.name}
                </option>
              ))}
            </Select>
            <Button variant="secondary" onClick={() => setMonth(shiftMonth(month, -1))}>
              ←
            </Button>
            <Input type="month" value={month} onChange={(e) => e.target.value && setMonth(e.target.value)} className="!w-40" />
            <Button variant="secondary" onClick={() => setMonth(shiftMonth(month, 1))}>
              →
            </Button>
          </>
        }
      />

      {lines.data?.length === 0 && <Card className="p-4 text-sm text-slate-500">Avval "Liniyalar" sahifasida liniya qo'shing.</Card>}

      {lineId !== null && (
        <div className="mb-3 flex flex-wrap items-center gap-2">
          {manage && <Button onClick={() => setAdding(true)}>+ Model qo'shish</Button>}
          {canLock && (
            <>
              <Button variant="secondary" onClick={() => confirm('Oydagi barcha kelgusi kunlarni tasdiqlaysizmi?') && lock.mutate({ from: firstDate, to: lastDate, action: 'lock' })}>
                Oyni tasdiqlash
              </Button>
              <Button variant="ghost" onClick={() => confirm("Oydagi kelgusi kunlar tasdig'ini bekor qilasizmi?") && lock.mutate({ from: firstDate, to: lastDate, action: 'unlock' })}>
                Tasdiqni bekor qilish
              </Button>
            </>
          )}
          <div className="ml-auto flex items-center gap-2">
            <Checkbox label="Fakt bilan" checked={withFacts} onChange={setWithFacts} />
            <Button
              variant="secondary"
              onClick={() => download(`/plans/export?line_id=${lineId}&month=${month}${withFacts ? '&facts=1' : ''}`, `reja_${month}.xlsx`).catch((e) => alert(e.message))}
            >
              Excel'ga eksport
            </Button>
            {manage && (
              <Button variant="secondary" onClick={() => setImporting(true)}>
                Excel'dan import
              </Button>
            )}
          </div>
        </div>
      )}

      {q.isLoading || (lineId !== null && !q.data) ? (
        lineId !== null && <Loading />
      ) : (
        q.data && (
          <Card className="overflow-auto">
            <table className="border-collapse text-xs">
              <thead>
                <tr>
                  <th rowSpan={2} className="sticky left-0 z-20 min-w-64 border-b border-r border-slate-200 bg-slate-50 px-3 py-2 text-left dark:border-slate-800 dark:bg-slate-800">
                    Model
                  </th>
                  {days.map((d) => {
                    const dt = new Date(d.date + 'T00:00:00')
                    return (
                      <th
                        key={d.date}
                        colSpan={shiftCount(d)}
                        className={'border-b border-r border-slate-200 px-1 py-1 dark:border-slate-800 ' + (d.status === 'locked' ? 'bg-slate-100 dark:bg-slate-800' : 'bg-white dark:bg-slate-900')}
                      >
                        <div className="font-semibold">{dt.getDate()}</div>
                        <div className="text-slate-500">{WEEKDAYS[dt.getDay()]}</div>
                        {canLock && !d.past ? (
                          <button
                            title={d.status === 'locked' ? "Tasdiqni bekor qilish" : 'Tasdiqlash'}
                            onClick={() => lock.mutate({ from: d.date, to: d.date, action: d.status === 'locked' ? 'unlock' : 'lock' })}
                            className="mt-0.5 rounded px-1 hover:bg-slate-200 dark:hover:bg-slate-700"
                          >
                            {d.status === 'locked' ? '🔒' : '🔓'}
                          </button>
                        ) : (
                          d.status === 'locked' && <span>🔒</span>
                        )}
                      </th>
                    )
                  })}
                </tr>
                <tr>
                  {days.flatMap((d) =>
                    d.shifts.map((s) => (
                      <th key={d.date + s.shift_no} className="border-b border-r border-slate-200 bg-slate-50 px-1 py-0.5 font-normal text-slate-500 dark:border-slate-800 dark:bg-slate-800/50">
                        {s.shift_no}
                      </th>
                    )),
                  )}
                </tr>
              </thead>
              <tbody>
                {rows.map((p) => (
                  <tr key={p.id}>
                    <td className="sticky left-0 z-10 border-b border-r border-slate-200 bg-white px-3 py-1 dark:border-slate-800 dark:bg-slate-900">
                      <div className="flex items-center justify-between gap-2">
                        <div className="min-w-0">
                          <div className="font-mono font-semibold">{p.prefix}</div>
                          <div className="truncate text-slate-500">{p.name}</div>
                        </div>
                        <label className="flex shrink-0 items-center gap-1" title="Rejadan oshib ketishi mumkin">
                          <input
                            type="checkbox"
                            disabled={!manage}
                            checked={p.allow_overplan}
                            onChange={(e) => overplan.mutate({ product_id: p.id, allow_overplan: e.target.checked })}
                          />
                          <span>oshishi</span>
                        </label>
                      </div>
                    </td>
                    {days.flatMap((d) =>
                      d.shifts.map((s) => {
                        const it = items.get(`${d.date}|${s.shift_no}|${p.id}`)
                        return (
                          <td key={d.date + s.shift_no} className={'border-b border-r border-slate-100 p-0 text-center dark:border-slate-800 ' + (d.status === 'locked' ? 'bg-slate-50 dark:bg-slate-800/40' : '')}>
                            <Cell
                              value={it?.planned_qty}
                              fact={withFacts || d.past ? it?.fact : undefined}
                              disabled={!manage || !d.editable}
                              onSave={(n) => saveCell.mutate({ date: d.date, shift_no: s.shift_no, product_id: p.id, planned_qty: n })}
                            />
                          </td>
                        )
                      }),
                    )}
                  </tr>
                ))}
                {rows.length === 0 && (
                  <tr>
                    <td className="px-3 py-4 text-slate-500">Bu oyda reja yo'q. "+ Model qo'shish" bilan boshlang.</td>
                  </tr>
                )}
              </tbody>
            </table>
          </Card>
        )
      )}

      {adding && (
        <AddProduct
          onClose={() => setAdding(false)}
          onPick={(p) => {
            setExtra((e) => [...e, p])
            setAdding(false)
          }}
        />
      )}
      {importing && lineId !== null && (
        <ImportDialog<PlanImportResult>
          title="Rejani Excel'dan import qilish"
          url={`/plans/import?line_id=${lineId}&month=${month}`}
          hint={'Faylda "Reja" varag\'i (eksport formatida) bo\'lishi kerak. Bo\'sh katak — 0 (qator o\'chiriladi). Tasdiqlangan va o\'tgan kunlar o\'zgartirilmaydi.'}
          canApply={(r) => r.errors.length === 0 && r.created + r.updated + r.deleted > 0}
          onClose={() => setImporting(false)}
          onApplied={refresh}
          render={(r) => (
            <div className="space-y-2">
              <div>
                Qo'shiladi: <b>{r.created}</b>, yangilanadi: <b>{r.updated}</b>, o'chiriladi: <b>{r.deleted}</b>, xatolar: <b>{r.errors.length}</b>
                {r.applied && <span className="ml-2 font-semibold text-green-600">Qo'llandi</span>}
              </div>
              {r.errors.map((e, i) => (
                <div key={i} className="text-red-600">
                  {e.row}-qator {e.col && `(${e.col})`}: {e.error}
                </div>
              ))}
            </div>
          )}
        />
      )}
    </div>
  )
}

function Cell({ value, fact, disabled, onSave }: { value?: number; fact?: number; disabled: boolean; onSave: (n: number) => void }) {
  const [text, setText] = useState(value === undefined ? '' : String(value))
  useEffect(() => setText(value === undefined ? '' : String(value)), [value])
  const commit = () => {
    const n = text.trim() === '' ? 0 : Number(text)
    if (!Number.isInteger(n) || n < 0) {
      setText(value === undefined ? '' : String(value))
      return
    }
    if (n !== (value ?? 0)) onSave(n)
  }
  return (
    <div className="w-14">
      <input
        value={text}
        disabled={disabled}
        inputMode="numeric"
        onChange={(e) => setText(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => e.key === 'Enter' && (e.target as HTMLInputElement).blur()}
        className="w-full bg-transparent px-1 py-1 text-center outline-none focus:bg-blue-50 disabled:cursor-not-allowed dark:focus:bg-slate-800"
      />
      {fact !== undefined && value !== undefined && (
        <div className={'pb-0.5 text-[10px] ' + (fact >= value ? 'text-green-600' : 'text-slate-400')}>{fact}</div>
      )}
    </div>
  )
}

function AddProduct({ onClose, onPick }: { onClose: () => void; onPick: (p: { id: number; prefix: string; name: string }) => void }) {
  const [s, setS] = useState('')
  const q = useQuery({ queryKey: ['meta-products', s], queryFn: () => get<{ id: number; prefix: string; name: string }[]>(`/meta/products?q=${encodeURIComponent(s)}&limit=30`) })
  return (
    <Modal title="Model qo'shish" onClose={onClose}>
      <Input placeholder="Prefiks yoki nom" value={s} onChange={(e) => setS(e.target.value)} autoFocus />
      <ul className="mt-3 max-h-80 divide-y divide-slate-100 overflow-y-auto dark:divide-slate-800">
        {q.data?.map((p) => (
          <li key={p.id}>
            <button onClick={() => onPick(p)} className="flex w-full gap-3 px-2 py-2 text-left text-sm hover:bg-slate-100 dark:hover:bg-slate-800">
              <span className="w-20 font-mono font-semibold">{p.prefix}</span>
              <span>{p.name}</span>
            </button>
          </li>
        ))}
        {q.data?.length === 0 && <li className="px-2 py-2 text-sm text-slate-500">Topilmadi</li>}
      </ul>
    </Modal>
  )
}
