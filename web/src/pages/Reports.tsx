import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { download, get, post, type PrinterBinding } from '../api'
import { useAuth } from '../auth'
import { Button, Card, Checkbox, ErrorMsg, Field, Input, Loading, Modal, Select } from '../components/ui'

interface Column {
  key: string
  label: string
  type: 'text' | 'int' | 'pct' | 'dur' | 'time' | 'id'
}
interface Table {
  title: string
  columns: Column[]
  rows: any[][]
  totals?: any[]
}
interface Report extends Table {
  name: string
  period: string
  generated: string
  tables?: Table[]
  total: number
  note?: string
}
interface Options {
  lines: { id: number; code: string; name: string }[]
  operators: { id: number; name: string }[]
  categories: { id: number; name: string }[]
  reasons: { id: number; name: string; category_id: number; kind: string }[]
  shifts: { no: number; name: string }[]
}

const TABS: { key: string; label: string; filters: string[] }[] = [
  { key: 'production', label: 'Ishlab chiqarish', filters: ['period', 'shift', 'lines', 'products', 'operator'] },
  { key: 'downtimes', label: "To'xtalishlar", filters: ['period', 'shift', 'lines', 'operator', 'stop'] },
  { key: 'downtime-analysis', label: "To'xtalish tahlili", filters: ['period', 'shift', 'lines', 'operator', 'stop'] },
  { key: 'shift-summary', label: 'Smena xulosasi', filters: ['date', 'lines'] },
  { key: 'hourly', label: 'Soatlik dinamika', filters: ['period', 'shift', 'lines', 'products', 'operator'] },
  { key: 'operators', label: 'Operatorlar', filters: ['period', 'shift', 'lines', 'operator'] },
  { key: 'labels', label: 'Labellar jurnali', filters: ['period', 'shift', 'lines', 'products', 'operator', 'labels'] },
  { key: 'handovers', label: 'Topshirishlar', filters: ['period', 'shift', 'lines', 'operator'] },
]

const ymd = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
const addDays = (d: Date, n: number) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n)

function preset(p: string): { from: string; to: string } {
  const t = new Date()
  switch (p) {
    case 'yesterday':
      return { from: ymd(addDays(t, -1)), to: ymd(addDays(t, -1)) }
    case 'week':
      return { from: ymd(addDays(t, -6)), to: ymd(t) }
    case 'month':
      return { from: ymd(new Date(t.getFullYear(), t.getMonth(), 1)), to: ymd(t) }
    default:
      return { from: ymd(t), to: ymd(t) }
  }
}

const fmtTime = (v: any) => {
  const d = new Date(v)
  return isNaN(d.getTime()) ? '' : d.toLocaleString('uz', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false })
}
const fmtDurS = (secs: number) => {
  const s = Math.round(secs)
  return `${Math.floor(s / 3600)}:${String(Math.floor((s % 3600) / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`
}

function cellText(v: any, t: Column['type']) {
  if (v === null || v === undefined || v === '') return ''
  switch (t) {
    case 'int':
      return Number(v).toLocaleString('uz')
    case 'pct':
      return Number(v).toFixed(1) + '%'
    case 'dur':
      return fmtDurS(Number(v))
    case 'time':
      return fmtTime(v)
    default:
      return String(v)
  }
}

function DataTable({ t, bars, actions }: { t: Table; bars?: string; actions?: (row: any[]) => React.ReactNode }) {
  const cols = t.columns.map((c, i) => ({ c, i })).filter((x) => x.c.type !== 'id')
  const numeric = (ty: string) => ty === 'int' || ty === 'pct' || ty === 'dur'
  return (
    <Card className="overflow-x-auto">
      <table className="w-full text-sm">
        <thead className="border-b border-slate-200 bg-slate-50 text-left text-xs uppercase text-slate-500 dark:border-slate-800 dark:bg-slate-800/50">
          <tr>
            {cols.map(({ c }) => (
              <th key={c.key} className={'px-3 py-2 font-medium ' + (numeric(c.type) ? 'text-right' : '')}>
                {c.label}
              </th>
            ))}
            {actions && <th />}
          </tr>
        </thead>
        <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
          {t.rows.map((r, ri) => (
            <tr key={ri} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
              {cols.map(({ c, i }) => (
                <td key={c.key} className={'px-3 py-1.5 ' + (numeric(c.type) ? 'text-right tabular-nums' : '')}>
                  {bars === c.key ? (
                    <div className="flex items-center justify-end gap-2">
                      <div className="h-2 w-24 overflow-hidden rounded bg-slate-200 dark:bg-slate-700">
                        <div className="h-full bg-blue-500" style={{ width: Math.min(100, Number(r[i]) || 0) + '%' }} />
                      </div>
                      {cellText(r[i], c.type)}
                    </div>
                  ) : (
                    cellText(r[i], c.type)
                  )}
                </td>
              ))}
              {actions && <td className="px-3 py-1.5 text-right">{actions(r)}</td>}
            </tr>
          ))}
          {t.rows.length === 0 && (
            <tr>
              <td colSpan={cols.length + 1} className="px-3 py-6 text-center text-slate-500">
                Ma'lumot yo'q
              </td>
            </tr>
          )}
        </tbody>
        {t.totals && t.rows.length > 0 && (
          <tfoot className="border-t-2 border-slate-300 bg-slate-50 font-semibold dark:border-slate-700 dark:bg-slate-800/50">
            <tr>
              {cols.map(({ c, i }) => (
                <td key={c.key} className={'px-3 py-2 ' + (numeric(c.type) ? 'text-right tabular-nums' : '')}>
                  {cellText(t.totals![i], c.type)}
                </td>
              ))}
              {actions && <td />}
            </tr>
          </tfoot>
        )}
      </table>
    </Card>
  )
}

/** Soatlik dinamika: oxirgi ("Jami") ustun bo'yicha ustunli grafik. */
function HourlyChart({ t }: { t: Table }) {
  const last = t.columns.length - 1
  const max = Math.max(1, ...t.rows.map((r) => Number(r[last]) || 0))
  return (
    <Card className="mb-4 p-4">
      <div className="flex h-40 items-end gap-1">
        {t.rows.map((r, i) => {
          const v = Number(r[last]) || 0
          return (
            <div key={i} className="flex min-w-0 flex-1 flex-col items-center justify-end" title={`${r[0]}: ${v}`}>
              <span className="text-[10px] text-slate-500">{v || ''}</span>
              <div className="w-full rounded-t bg-blue-500" style={{ height: (v / max) * 100 + '%', minHeight: v ? 2 : 0 }} />
            </div>
          )
        })}
      </div>
      <div className="mt-1 flex gap-1">
        {t.rows.map((r, i) => (
          <span key={i} className="min-w-0 flex-1 truncate text-center text-[10px] text-slate-500">
            {String(r[0]).slice(-5, -3)}
          </span>
        ))}
      </div>
    </Card>
  )
}

export default function Reports() {
  const { can } = useAuth()
  const qc = useQueryClient()
  const [tab, setTab] = useState('production')
  const [pr, setPr] = useState('today')
  const [range, setRange] = useState(preset('today'))
  const [date, setDate] = useState(ymd(new Date()))
  const [shift, setShift] = useState('')
  const [lines, setLines] = useState<number[]>([])
  const [products, setProducts] = useState<{ id: number; label: string }[]>([])
  const [operator, setOperator] = useState('')
  const [category, setCategory] = useState('')
  const [reason, setReason] = useState('')
  const [kind, setKind] = useState('')
  const [q, setQ] = useState('')
  const [status, setStatus] = useState('')
  const [page, setPage] = useState(0)
  const [pickProduct, setPickProduct] = useState(false)
  const [voiding, setVoiding] = useState<any[] | null>(null)
  const [reprinting, setReprinting] = useState<any[] | null>(null)
  const PAGE = 100

  const opts = useQuery({ queryKey: ['report-options'], queryFn: () => get<Options>('/reports/options') })
  const def = TABS.find((x) => x.key === tab)!
  const has = (f: string) => def.filters.includes(f)

  const params = useMemo(() => {
    const p = new URLSearchParams()
    if (has('date')) {
      p.set('date', date)
      p.set('shift', shift || String(opts.data?.shifts[0]?.no ?? 1))
    } else {
      p.set('from', range.from)
      p.set('to', range.to)
      if (shift) p.set('shift', shift)
    }
    if (lines.length) p.set('lines', lines.join(','))
    if (has('products') && products.length) p.set('products', products.map((x) => x.id).join(','))
    if (has('operator') && operator) p.set('operator', operator)
    if (has('stop')) {
      if (category) p.set('category', category)
      if (reason) p.set('reason', reason)
      if (kind) p.set('kind', kind)
    }
    if (has('labels')) {
      if (q.trim()) p.set('q', q.trim())
      if (status) p.set('status', status)
      p.set('limit', String(PAGE))
      p.set('offset', String(page * PAGE))
    }
    return p.toString()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, range, date, shift, lines, products, operator, category, reason, kind, q, status, page, opts.data])

  const rep = useQuery({ queryKey: ['report', tab, params], queryFn: () => get<Report>(`/reports/${tab}?${params}`), enabled: !!opts.data, retry: false, placeholderData: (p) => p })
  const bindings = useQuery({ queryKey: ['printers'], queryFn: () => get<PrinterBinding[]>('/printers'), enabled: reprinting !== null })

  const reload = () => qc.invalidateQueries({ queryKey: ['report'] })
  const reset = () => setPage(0)

  const labelActions =
    tab === 'labels' && (can('labels.void', 'manage') || can('labels.reprint', 'manage'))
      ? (row: any[]) => (
          <div className="flex justify-end gap-1">
            {can('labels.reprint', 'manage') && row[6] === 'Chop etilgan' && (
              <Button variant="ghost" onClick={() => setReprinting(row)}>
                Qayta chop
              </Button>
            )}
            {can('labels.void', 'manage') && row[6] === 'Chop etilgan' && (
              <Button variant="ghost" onClick={() => setVoiding(row)}>
                Bekor qilish
              </Button>
            )}
          </div>
        )
      : undefined

  const exportParams = params.replace(/&?(limit|offset)=\d+/g, '')

  return (
    <div>
      <div className="mb-4 flex items-center justify-between gap-3">
        <h1 className="text-xl font-semibold">Hisobotlar</h1>
        <Button variant="secondary" onClick={() => download(`/reports/${tab}/export?${exportParams}`, `hisobot_${tab}.xlsx`).catch((e) => alert(e.message))}>
          Excel'ga eksport
        </Button>
      </div>

      <div className="mb-4 flex flex-wrap gap-1 border-b border-slate-200 dark:border-slate-800">
        {TABS.map((t) => (
          <button
            key={t.key}
            onClick={() => {
              setTab(t.key)
              reset()
            }}
            className={'-mb-px border-b-2 px-3 py-2 text-sm ' + (tab === t.key ? 'border-blue-600 font-semibold text-blue-600' : 'border-transparent text-slate-600 hover:text-slate-900 dark:text-slate-400')}
          >
            {t.label}
          </button>
        ))}
      </div>

      <Card className="mb-4 p-3">
        <div className="grid grid-cols-2 gap-3 md:grid-cols-4 xl:grid-cols-6">
          {has('period') && (
            <>
              <Field label="Davr">
                <Select
                  value={pr}
                  onChange={(e) => {
                    setPr(e.target.value)
                    if (e.target.value !== 'custom') setRange(preset(e.target.value))
                    reset()
                  }}
                >
                  <option value="today">Bugun</option>
                  <option value="yesterday">Kecha</option>
                  <option value="week">Oxirgi 7 kun</option>
                  <option value="month">Shu oy</option>
                  <option value="custom">Ixtiyoriy</option>
                </Select>
              </Field>
              <Field label="Dan">
                <Input type="date" value={range.from} onChange={(e) => { setPr('custom'); setRange({ ...range, from: e.target.value }); reset() }} />
              </Field>
              <Field label="Gacha">
                <Input type="date" value={range.to} onChange={(e) => { setPr('custom'); setRange({ ...range, to: e.target.value }); reset() }} />
              </Field>
            </>
          )}
          {has('date') && (
            <Field label="Sana (reja sanasi)">
              <Input type="date" value={date} onChange={(e) => setDate(e.target.value)} />
            </Field>
          )}
          {(has('shift') || has('date')) && (
            <Field label="Smena">
              <Select value={shift} onChange={(e) => { setShift(e.target.value); reset() }}>
                {has('shift') && <option value="">Hammasi</option>}
                {opts.data?.shifts.map((s) => (
                  <option key={s.no} value={s.no}>
                    {s.name}
                  </option>
                ))}
              </Select>
            </Field>
          )}
          {has('operator') && (
            <Field label="Operator">
              <Select value={operator} onChange={(e) => { setOperator(e.target.value); reset() }}>
                <option value="">Hammasi</option>
                {opts.data?.operators.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.name}
                  </option>
                ))}
              </Select>
            </Field>
          )}
          {has('stop') && (
            <>
              <Field label="Toifa">
                <Select value={category} onChange={(e) => { setCategory(e.target.value); setReason(''); reset() }}>
                  <option value="">Hammasi</option>
                  {opts.data?.categories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Sabab">
                <Select value={reason} onChange={(e) => { setReason(e.target.value); reset() }}>
                  <option value="">Hammasi</option>
                  {opts.data?.reasons.filter((r) => !category || r.category_id === Number(category)).map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Tur">
                <Select value={kind} onChange={(e) => { setKind(e.target.value); reset() }}>
                  <option value="">Hammasi</option>
                  <option value="planned">Rejali</option>
                  <option value="unplanned">Rejasiz</option>
                </Select>
              </Field>
            </>
          )}
          {has('labels') && (
            <>
              <Field label="Seriya bo'yicha qidirish">
                <Input value={q} placeholder="seriya" onChange={(e) => { setQ(e.target.value); reset() }} />
              </Field>
              <Field label="Holat">
                <Select value={status} onChange={(e) => { setStatus(e.target.value); reset() }}>
                  <option value="">Hammasi</option>
                  <option value="printed">Chop etilgan</option>
                  <option value="voided">Bekor qilingan</option>
                  <option value="failed">Xato</option>
                </Select>
              </Field>
            </>
          )}
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1">
          <span className="text-xs font-medium text-slate-500">Liniyalar:</span>
          {opts.data?.lines.map((l) => (
            <Checkbox key={l.id} label={l.name} checked={lines.includes(l.id)} onChange={(v) => { setLines(v ? [...lines, l.id] : lines.filter((x) => x !== l.id)); reset() }} />
          ))}
          {has('products') && (
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-xs font-medium text-slate-500">Modellar:</span>
              {products.map((p) => (
                <button key={p.id} onClick={() => { setProducts(products.filter((x) => x.id !== p.id)); reset() }} className="rounded bg-blue-100 px-2 py-0.5 text-xs text-blue-800 dark:bg-blue-900/40 dark:text-blue-200">
                  {p.label} ✕
                </button>
              ))}
              <Button variant="ghost" onClick={() => setPickProduct(true)}>
                + Model
              </Button>
            </div>
          )}
        </div>
      </Card>

      {rep.isError && <ErrorMsg error={(rep.error as Error).message} />}
      {!rep.data ? (
        !rep.isError && <Loading />
      ) : (
        <div className="space-y-4">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <h2 className="text-lg font-semibold">{rep.data.title}</h2>
            <span className="text-sm text-slate-500">{rep.data.period}</span>
          </div>
          {rep.data.note && <div className="rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:bg-amber-900/30 dark:text-amber-200">{rep.data.note}</div>}
          {tab === 'hourly' && rep.data.rows.length > 0 && <HourlyChart t={rep.data} />}
          <DataTable t={rep.data} bars={tab === 'downtime-analysis' ? 'share' : undefined} actions={labelActions} />
          {tab === 'labels' && rep.data.total > PAGE && (
            <div className="flex items-center justify-between text-sm text-slate-500">
              <span>
                {page * PAGE + 1}–{Math.min(rep.data.total, (page + 1) * PAGE)} / {rep.data.total}
              </span>
              <div className="flex gap-2">
                <Button variant="secondary" disabled={page === 0} onClick={() => setPage(page - 1)}>
                  ← Oldingi
                </Button>
                <Button variant="secondary" disabled={(page + 1) * PAGE >= rep.data.total} onClick={() => setPage(page + 1)}>
                  Keyingi →
                </Button>
              </div>
            </div>
          )}
          {rep.data.tables?.map((t) => (
            <div key={t.title}>
              <h3 className="mb-2 mt-2 font-semibold">{t.title}</h3>
              <DataTable t={t} />
            </div>
          ))}
        </div>
      )}

      {pickProduct && (
        <ProductPicker
          onClose={() => setPickProduct(false)}
          onPick={(p) => {
            if (!products.some((x) => x.id === p.id)) setProducts([...products, p])
            setPickProduct(false)
            reset()
          }}
        />
      )}
      {voiding && <VoidDialog row={voiding} onClose={() => setVoiding(null)} onDone={() => { setVoiding(null); reload() }} />}
      {reprinting && (
        <ReprintDialog row={reprinting} bindings={(bindings.data ?? []).filter((b) => b.line_name === reprinting[3])} onClose={() => setReprinting(null)} onDone={() => { setReprinting(null); reload() }} />
      )}
    </div>
  )
}

function ProductPicker({ onClose, onPick }: { onClose: () => void; onPick: (p: { id: number; label: string }) => void }) {
  const [s, setS] = useState('')
  const q = useQuery({ queryKey: ['meta-products', s], queryFn: () => get<{ id: number; prefix: string; name: string }[]>(`/meta/products?q=${encodeURIComponent(s)}&limit=30`) })
  return (
    <Modal title="Model tanlash" onClose={onClose}>
      <Input placeholder="Prefiks yoki nom" value={s} onChange={(e) => setS(e.target.value)} autoFocus />
      <ul className="mt-3 max-h-80 divide-y divide-slate-100 overflow-y-auto dark:divide-slate-800">
        {q.data?.map((p) => (
          <li key={p.id}>
            <button onClick={() => onPick({ id: p.id, label: p.prefix })} className="flex w-full gap-3 px-2 py-2 text-left text-sm hover:bg-slate-100 dark:hover:bg-slate-800">
              <span className="w-20 font-mono font-semibold">{p.prefix}</span>
              <span>{p.name}</span>
            </button>
          </li>
        ))}
      </ul>
    </Modal>
  )
}

function VoidDialog({ row, onClose, onDone }: { row: any[]; onClose: () => void; onDone: () => void }) {
  const [reason, setReason] = useState('')
  const m = useMutation({ mutationFn: () => post(`/reports/labels/${row[0]}/void`, { reason }), onSuccess: onDone })
  return (
    <Modal title={`Labelni bekor qilish: ${row[1]}`} onClose={onClose}>
      <div className="space-y-3">
        <p className="text-sm text-slate-500">Label hisobdan chiqariladi (reja bajarilishi kamayadi). Bu amal audit jurnaliga yoziladi.</p>
        <Field label="Sabab (majburiy)">
          <Input value={reason} onChange={(e) => setReason(e.target.value)} autoFocus />
        </Field>
        <ErrorMsg error={m.isError ? (m.error as Error).message : null} />
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Bekor qilish
          </Button>
          <Button variant="danger" disabled={!reason.trim() || m.isPending} onClick={() => m.mutate()}>
            Bekor qilish
          </Button>
        </div>
      </div>
    </Modal>
  )
}

function ReprintDialog({ row, bindings, onClose, onDone }: { row: any[]; bindings: PrinterBinding[]; onClose: () => void; onDone: () => void }) {
  const [binding, setBinding] = useState<number>(0)
  const [reason, setReason] = useState('')
  const b = binding || bindings[0]?.id || 0
  const m = useMutation({ mutationFn: () => post(`/reports/labels/${row[0]}/reprint`, { binding_id: b, reason }), onSuccess: onDone })
  return (
    <Modal title={`Qayta chop etish: ${row[1]}`} onClose={onClose}>
      <div className="space-y-3">
        <p className="text-sm text-slate-500">Xuddi shu seriya bilan chop etiladi, hisob oshmaydi.</p>
        <Field label="Printer bog'lamasi">
          <Select value={b} onChange={(e) => setBinding(Number(e.target.value))}>
            {bindings.map((x) => (
              <option key={x.id} value={x.id}>
                {x.printer_name} — {x.label_template_name}
              </option>
            ))}
          </Select>
        </Field>
        {bindings.length === 0 && <div className="text-sm text-red-600">Bu liniya uchun printer bog'lamasi yo'q</div>}
        <Field label="Sabab (majburiy)">
          <Input value={reason} onChange={(e) => setReason(e.target.value)} />
        </Field>
        <ErrorMsg error={m.isError ? (m.error as Error).message : null} />
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Bekor qilish
          </Button>
          <Button disabled={!reason.trim() || !b || m.isPending} onClick={() => m.mutate()}>
            Chop etish
          </Button>
        </div>
      </div>
    </Modal>
  )
}

