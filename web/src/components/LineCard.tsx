import { fmtClock, fmtDur, type DashLine } from '../live'

export const STATE_META: Record<string, { label: string; bar: string; text: string }> = {
  running: { label: 'ISHLAYAPTI', bar: '#16a34a', text: '#16a34a' },
  stopped: { label: "TO'XTAGAN", bar: '#dc2626', text: '#ef4444' },
  handover: { label: 'TOPSHIRISH', bar: '#f59e0b', text: '#f59e0b' },
  shift_end: { label: 'SMENA TUGADI', bar: '#f59e0b', text: '#f59e0b' },
  waiting: { label: 'BOSHLANMAGAN', bar: '#64748b', text: '#94a3b8' },
  no_operator: { label: 'OPERATORSIZ', bar: '#64748b', text: '#94a3b8' },
  system_down: { label: 'TIZIM ISHLAMAGAN', bar: '#7c3aed', text: '#a78bfa' },
  past: { label: 'SMENA', bar: '#475569', text: '#94a3b8' },
}

/** Liniya kartochkasi: o'lchamga moslashadi (container query birliklari), shuning uchun panel va TV rejimida bir xil. */
export default function LineCard({ line, now, onClick, tv }: { line: DashLine; now: number; onClick?: () => void; tv?: boolean }) {
  const meta = STATE_META[line.state] ?? STATE_META.no_operator
  const pct = line.planned > 0 ? Math.round((line.fact / line.planned) * 100) : 0
  const since = line.state_since ? Date.parse(line.state_since) : 0
  const showTimer = line.state !== 'past' && since > 0
  const stopLike = line.state === 'stopped' || line.state === 'handover' || line.state === 'shift_end'
  return (
    <div style={{ containerType: 'inline-size' }} className="min-w-0">
      <div
        onClick={onClick}
        className={
          'overflow-hidden rounded-xl border ' +
          (tv ? 'border-slate-700 bg-slate-900 text-slate-100' : 'cursor-pointer border-slate-200 bg-white hover:shadow-md dark:border-slate-800 dark:bg-slate-900')
        }
      >
        <div style={{ background: meta.bar, padding: '2.5cqw 4cqw' }} className="flex items-center justify-between text-white">
          <span style={{ fontSize: '5.5cqw' }} className="font-bold tracking-wide">
            {meta.label}
          </span>
          {showTimer && (
            <span style={{ fontSize: '5.5cqw' }} className="font-mono font-bold tabular-nums">
              {fmtClock(now - since)}
            </span>
          )}
        </div>
        <div style={{ padding: '4cqw' }}>
          <div className="flex items-baseline justify-between gap-2">
            <span style={{ fontSize: '7cqw' }} className="truncate font-bold">
              {line.name}
            </span>
            <span style={{ fontSize: '4cqw' }} className="shrink-0 font-mono opacity-60">
              {line.code}
            </span>
          </div>
          <div style={{ fontSize: '4.6cqw', minHeight: '10cqw' }} className="opacity-80">
            {stopLike ? (
              <span style={{ color: meta.text }} className="font-semibold">
                {line.reason}
                {line.fault && <span className="block font-medium opacity-90">⚠ {line.fault}</span>}
              </span>
            ) : (
              line.product || (line.state === 'past' ? '' : 'Model tanlanmagan')
            )}
            {line.operator && <div className="opacity-70">{line.operator}</div>}
          </div>
          <div className="flex items-end justify-between" style={{ marginTop: '2cqw' }}>
            <span style={{ fontSize: '17cqw', lineHeight: 1 }} className="font-bold tabular-nums">
              {line.fact}
              <span style={{ fontSize: '8cqw' }} className="font-normal opacity-60">
                {' '}
                / {line.planned}
              </span>
            </span>
            <span style={{ fontSize: '8cqw' }} className="font-bold tabular-nums">
              {line.planned > 0 ? pct + '%' : '—'}
            </span>
          </div>
          <div style={{ height: '2.2cqw', marginTop: '2.5cqw' }} className="overflow-hidden rounded-full bg-slate-200 dark:bg-slate-700">
            <div style={{ width: Math.min(100, pct) + '%', background: meta.bar }} className="h-full" />
          </div>
          <div style={{ fontSize: '4cqw', marginTop: '2.5cqw' }} className="flex justify-between opacity-70">
            <span>Oxirgi soatda: {line.last_hour}</span>
            <span>To'xtalish: {fmtDur(line.downtime_seconds)}</span>
          </div>
        </div>
      </div>
    </div>
  )
}
