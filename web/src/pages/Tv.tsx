import { useEffect, useState } from 'react'
import LineCard, { STATE_META } from '../components/LineCard'
import { fmtDur, hhmm, useLive, useNow } from '../live'

// Kartochka kengligi / balandligi (taxminan): ekranga sig'ishi uchun hisoblashda ishlatiladi
const CARD_ASPECT = 1.05

/** TV rejim: menyusiz to'liq ekran, katta kartochkalar, ekran o'lchamiga moslashadi (REJA.md 10.3). */
export default function Tv() {
  const { snap, connected, offsetMs, authError } = useLive()
  const now = useNow(offsetMs)
  const [size, setSize] = useState({ w: window.innerWidth, h: window.innerHeight })
  const [idle, setIdle] = useState(false)
  const [full, setFull] = useState(!!document.fullscreenElement)

  useEffect(() => {
    const onResize = () => setSize({ w: window.innerWidth, h: window.innerHeight })
    const onFs = () => setFull(!!document.fullscreenElement)
    window.addEventListener('resize', onResize)
    document.addEventListener('fullscreenchange', onFs)
    return () => {
      window.removeEventListener('resize', onResize)
      document.removeEventListener('fullscreenchange', onFs)
    }
  }, [])
  // sichqoncha harakatsiz qolsa kursor va tugmalar yashiriladi
  useEffect(() => {
    let t: ReturnType<typeof setTimeout>
    const wake = () => {
      setIdle(false)
      clearTimeout(t)
      t = setTimeout(() => setIdle(true), 4000)
    }
    wake()
    window.addEventListener('mousemove', wake)
    window.addEventListener('keydown', wake)
    return () => {
      clearTimeout(t)
      window.removeEventListener('mousemove', wake)
      window.removeEventListener('keydown', wake)
    }
  }, [])

  const lines = snap?.lines ?? []
  // Kartochkalar ekranga eng katta bo'lib sig'adigan ustunlar soni
  const headerH = 110
  const availH = Math.max(200, size.h - headerH - 24)
  let cols = 1
  let best = 0
  for (let c = 1; c <= Math.max(1, lines.length); c++) {
    const rows = Math.ceil(lines.length / c)
    const cw = size.w / c
    const ch = availH / rows
    const score = Math.min(cw, ch * CARD_ASPECT)
    if (score > best) {
      best = score
      cols = c
    }
  }

  return (
    <div className="flex h-screen w-screen flex-col overflow-hidden bg-slate-950 text-slate-100" style={{ cursor: idle ? 'none' : 'default' }}>
      <div className="flex items-center justify-between px-6" style={{ height: headerH }}>
        <div>
          <img src="/premier-logo.png" alt="Premier" className="mb-1 h-6 w-auto" />
          <div className="text-3xl font-bold">{snap?.org || 'Premier Nazorat'}</div>
          <div className="text-lg text-slate-400">{snap?.shift ? `${snap.shift.name} · ${hhmm(snap.shift.start)}–${hhmm(snap.shift.end)}` : 'Hozir smena vaqti emas'}</div>
        </div>
        <div className="flex items-center gap-8 text-center">
          <Big label="Chiqarilgan" value={snap?.totals.fact ?? 0} sub={`reja ${snap?.totals.planned ?? 0}`} />
          <Big label="Ishlayapti" value={snap?.totals.running ?? 0} color={STATE_META.running.text} />
          <Big label="To'xtagan" value={snap?.totals.stopped ?? 0} color={STATE_META.stopped.text} />
          <Big label="To'xtalish" value={fmtDur(snap?.totals.downtime_seconds ?? 0)} small />
        </div>
        <div className="text-right">
          <div className="font-mono text-5xl font-bold tabular-nums">{new Date(now).toLocaleTimeString('uz', { hour: '2-digit', minute: '2-digit', hour12: false })}</div>
          <div className="flex items-center justify-end gap-2 text-sm text-slate-400">
            <span className={'inline-block h-2.5 w-2.5 rounded-full ' + (connected ? 'bg-green-500' : 'bg-amber-500')} />
            {connected ? 'jonli' : 'aloqa uzilgan'}
            {!idle && !full && (
              <button onClick={() => document.documentElement.requestFullscreen?.()} className="ml-3 rounded border border-slate-600 px-2 py-0.5 hover:bg-slate-800">
                To'liq ekran
              </button>
            )}
          </div>
        </div>
      </div>
      {authError && !snap && (
        <div className="flex flex-1 items-center justify-center p-10 text-center text-3xl text-amber-400">
          TV kaliti yaroqsiz yoki bekor qilingan.
          <br />
          Yangi kalitni "Jonli panel → TV kalitlari" sahifasidan oling.
        </div>
      )}
      <div className="grid flex-1 content-center gap-3 px-3 pb-3" style={{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))` }}>
        {lines.map((l) => (
          <div key={l.id} className="mx-auto w-full" style={{ maxWidth: Math.floor((availH / Math.ceil(lines.length / cols)) * CARD_ASPECT) }}>
            <LineCard line={l} now={now} tv />
          </div>
        ))}
        {snap && lines.length === 0 && <div className="col-span-full p-10 text-center text-2xl text-slate-500">Faol liniyalar yo'q</div>}
      </div>
    </div>
  )
}

function Big({ label, value, sub, color, small }: { label: string; value: string | number; sub?: string; color?: string; small?: boolean }) {
  return (
    <div>
      <div className="text-sm uppercase text-slate-400">{label}</div>
      <div className={(small ? 'text-3xl' : 'text-5xl') + ' font-bold tabular-nums'} style={color ? { color } : undefined}>
        {value}
      </div>
      {sub && <div className="text-sm text-slate-400">{sub}</div>}
    </div>
  )
}
