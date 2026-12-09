import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { get, post } from '../api'
import { useAuth } from '../auth'
import { Badge, Button, Card, ErrorMsg, Loading, PageHeader, Table, Td } from '../components/ui'

interface BackupFile {
  name: string
  size: number
  modified: string
}
interface BackupResult {
  file: string
  size: number
  started: string
  duration_seconds: number
  copied: boolean
  error?: string
}
interface SystemStatus {
  version: string
  started: string
  uptime_seconds: number
  server_time: string
  timezone: string
  go: string
  os: string
  db: { version: string; size_mb: number; ping_ms: number; pool: { max: number; in_use: number; idle: number; waited: number } }
  disks: { path: string; free_gb: number; total_gb: number; free_pct: number; available: boolean }[]
  live: { ws_clients: number }
  print: { pending: number; failed_last_hour: number }
  lines: { active: number; with_operator: number }
  telegram: { bot: { token_set: boolean; bot: string; poll_error: string }; queued: number }
  warnings: string[]
  backup?: {
    dir: string
    copy_dir: string
    interval_hours: number
    keep_days: number
    running: boolean
    last: BackupResult | null
    last_ok: BackupResult | null
    files: BackupFile[]
    copy_files: BackupFile[]
  }
}

const fmtT = (iso: string) => new Date(iso).toLocaleString('uz', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false })
const fmtMB = (b: number) => (b / (1 << 20)).toFixed(1) + ' MB'
const fmtUp = (s: number) => {
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  return d > 0 ? `${d} kun ${h} s` : h > 0 ? `${h} s ${m} daq` : `${m} daq`
}

function Item({ label, value, sub }: { label: string; value: React.ReactNode; sub?: string }) {
  return (
    <Card className="p-4">
      <div className="text-xs uppercase text-slate-500">{label}</div>
      <div className="mt-1 text-xl font-semibold">{value}</div>
      {sub && <div className="text-sm text-slate-500">{sub}</div>}
    </Card>
  )
}

export default function System() {
  const { me } = useAuth()
  const qc = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const q = useQuery({ queryKey: ['system'], queryFn: () => get<SystemStatus>('/system/status'), refetchInterval: 10000, enabled: !!me?.is_superadmin })
  const backup = useMutation({
    mutationFn: () => post('/system/backup'),
    onSuccess: () => setTimeout(() => qc.invalidateQueries({ queryKey: ['system'] }), 3000),
    onError: (e: any) => setError(e.message),
  })

  if (!me?.is_superadmin) return <div className="p-6 text-sm text-slate-500">Bu sahifa faqat superadmin uchun.</div>
  if (q.isLoading || !q.data) return <Loading />
  const s = q.data
  const b = s.backup

  return (
    <div>
      <PageHeader title="Tizim holati" />
      {error && <div className="mb-3"><ErrorMsg error={error} /></div>}
      {s.warnings.length > 0 && (
        <div className="mb-4 space-y-1 rounded-md bg-amber-50 p-3 text-sm text-amber-900 dark:bg-amber-900/30 dark:text-amber-100">
          {s.warnings.map((w, i) => (
            <div key={i}>⚠ {w}</div>
          ))}
        </div>
      )}
      <div className="mb-6 grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
        <Item label="Server" value={s.version} sub={`ishlagan: ${fmtUp(s.uptime_seconds)}`} />
        <Item label="Server vaqti" value={new Date(s.server_time).toLocaleTimeString('uz', { hour12: false })} sub={s.timezone} />
        <Item label="Baza" value={`${s.db.ping_ms} ms`} sub={`PostgreSQL ${s.db.version} · ${s.db.size_mb.toFixed(0)} MB`} />
        <Item label="Baza ulanishlari" value={`${s.db.pool.in_use} / ${s.db.pool.max}`} sub={`bo'sh: ${s.db.pool.idle}`} />
        <Item label="Liniyalar" value={`${s.lines.with_operator} / ${s.lines.active}`} sub="operator bilan / faol" />
        <Item label="Jonli panel" value={s.live.ws_clients} sub="ulangan mijozlar" />
        <Item label="Chop etilmoqda" value={s.print.pending} sub={`oxirgi soatda xato: ${s.print.failed_last_hour}`} />
        <Item
          label="Telegram"
          value={s.telegram.bot.token_set ? (s.telegram.bot.poll_error ? <Badge tone="red">Xato</Badge> : <Badge tone="green">Ishlayapti</Badge>) : <Badge>O'chiq</Badge>}
          sub={`navbatda: ${s.telegram.queued}`}
        />
        {s.disks.map((d, i) => (
          <Item key={i} label={i === 0 ? 'Disk (server)' : i === 1 ? 'Disk (zaxira)' : 'Disk (zaxira nusxa)'} value={d.available ? `${d.free_gb.toFixed(0)} GB bo'sh` : '—'} sub={d.available ? `${d.free_pct.toFixed(0)}% · ${d.path}` : d.path} />
        ))}
      </div>

      {b && (
        <>
          <div className="mb-2 flex items-center justify-between">
            <h2 className="font-semibold">Zaxira nusxalar</h2>
            <Button onClick={() => { setError(null); backup.mutate() }} disabled={b.running || backup.isPending}>
              {b.running ? 'Nusxa olinmoqda…' : 'Hozir nusxa olish'}
            </Button>
          </div>
          <Card className="mb-3 p-4 text-sm">
            <div>
              Har <b>{b.interval_hours} soatda</b>, {b.keep_days} kun saqlanadi. Papka: <code>{b.dir}</code>
              {b.copy_dir ? (
                <>
                  , ikkinchi nusxa: <code>{b.copy_dir}</code>
                </>
              ) : (
                <span className="text-amber-600"> · ikkinchi nusxa joyi belgilanmagan</span>
              )}
            </div>
            {b.last_ok && (
              <div className="mt-1 text-slate-500">
                Oxirgi muvaffaqiyatli: {fmtT(b.last_ok.started)} ({fmtMB(b.last_ok.size)}, {b.last_ok.duration_seconds.toFixed(1)} s)
              </div>
            )}
            {b.last?.error && <div className="mt-1 text-red-600">Oxirgi urinish xatosi: {b.last.error}</div>}
          </Card>
          <Table head={['Fayl', 'Hajmi', 'Vaqt', 'Ikkinchi nusxa']}>
            {b.files.map((f) => (
              <tr key={f.name}>
                <Td className="font-mono text-xs">{f.name}</Td>
                <Td>{fmtMB(f.size)}</Td>
                <Td>{fmtT(f.modified)}</Td>
                <Td>{b.copy_dir ? (b.copy_files.some((c) => c.name === f.name) ? <Badge tone="green">Bor</Badge> : <Badge tone="amber">Yo'q</Badge>) : '—'}</Td>
              </tr>
            ))}
            {b.files.length === 0 && (
              <tr>
                <Td className="text-slate-500">Hali zaxira nusxa yo'q (birinchisi serverni ishga tushirgandan 2 daqiqa keyin olinadi)</Td>
              </tr>
            )}
          </Table>
        </>
      )}
    </div>
  )
}
