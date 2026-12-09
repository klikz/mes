import { useEffect, useRef, useState } from 'react'
import { ApiError, get, getToken } from './api'

export interface DashShift {
  shift_no: number
  name: string
  plan_date: string
  start: string
  end: string
  current: boolean
}
export interface DashLine {
  id: number
  code: string
  name: string
  state: 'no_operator' | 'waiting' | 'running' | 'stopped' | 'handover' | 'shift_end' | 'past'
  state_since: string | null
  operator: string
  product: string
  reason: string
  reason_kind: string
  fault: string
  planned: number
  fact: number
  last_hour: number
  downtime_seconds: number
}
export interface DashSnapshot {
  type: string
  server_time: string
  org: string
  shift: DashShift | null
  totals: { fact: number; planned: number; running: number; stopped: number; handover: number; idle: number; downtime_seconds: number; lines: number }
  lines: DashLine[]
}
export interface TimelineSeg {
  state: string
  reason: string
  kind: string
  fault?: string
  resolution?: string
  note?: string
  start: string
  end: string
  seconds: number
}
export interface LineDetail {
  line: { id: number; code: string; name: string }
  shift: DashShift
  effective_end: string
  timeline: TimelineSeg[]
  summary: Record<string, number>
  downtimes: TimelineSeg[]
  products: { product: string; planned: number; count: number }[]
  labels: { serial: string; product: string; printed_at: string; operator: string }[]
}

/** Jonli panel: WebSocket orqali; uzilsa avtomatik qayta ulanadi, shu vaqt HTTP orqali yangilab turadi. */
export function useLive(enabled = true) {
  const [snap, setSnap] = useState<DashSnapshot | null>(null)
  const [connected, setConnected] = useState(false)
  const [offsetMs, setOffsetMs] = useState(0)
  const [authError, setAuthError] = useState(false)
  const alive = useRef(true)

  useEffect(() => {
    if (!enabled) return
    alive.current = true
    let ws: WebSocket | null = null
    let retry: ReturnType<typeof setTimeout> | undefined
    let poll: ReturnType<typeof setInterval> | undefined

    const apply = (d: DashSnapshot) => {
      setSnap(d)
      const t = Date.parse(d.server_time)
      if (!Number.isNaN(t)) setOffsetMs(t - Date.now())
    }
    const startPoll = () => {
      if (poll) return
      const tick = () =>
        get<DashSnapshot>('/dashboard')
          .then((d) => {
            setAuthError(false)
            apply(d)
          })
          .catch((e) => {
            if (e instanceof ApiError && (e.status === 401 || e.status === 403)) setAuthError(true)
          })
      tick()
      poll = setInterval(tick, 5000)
    }
    const stopPoll = () => {
      if (poll) clearInterval(poll)
      poll = undefined
    }
    const connect = () => {
      if (!alive.current) return
      const proto = location.protocol === 'https:' ? 'wss' : 'ws'
      ws = new WebSocket(`${proto}://${location.host}/api/live?token=${encodeURIComponent(getToken() ?? '')}`)
      ws.onopen = () => {
        setConnected(true)
        stopPoll()
      }
      ws.onmessage = (e) => {
        try {
          apply(JSON.parse(e.data))
        } catch {
          /* ignore */
        }
      }
      ws.onclose = () => {
        setConnected(false)
        startPoll()
        if (alive.current) retry = setTimeout(connect, 3000)
      }
      ws.onerror = () => ws?.close()
    }
    connect()
    return () => {
      alive.current = false
      if (retry) clearTimeout(retry)
      stopPoll()
      ws?.close()
    }
  }, [enabled])

  return { snap, connected, offsetMs, authError }
}

/** Har soniyada yangilanadigan server vaqti (ms). */
export function useNow(offsetMs: number) {
  const [now, setNow] = useState(() => Date.now() + offsetMs)
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now() + offsetMs), 1000)
    setNow(Date.now() + offsetMs)
    return () => clearInterval(t)
  }, [offsetMs])
  return now
}

export const fmtClock = (ms: number) => {
  const s = Math.max(0, Math.floor(ms / 1000))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = s % 60
  return `${h}:${String(m).padStart(2, '0')}:${String(sec).padStart(2, '0')}`
}

/** 1 s 23 daq */
export const fmtDur = (secs: number) => {
  const s = Math.max(0, Math.round(secs))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (h > 0) return `${h} s ${m} daq`
  if (m > 0) return `${m} daq`
  return `${s} s`
}

export const hhmm = (iso: string) => new Date(iso).toLocaleTimeString('uz', { hour: '2-digit', minute: '2-digit', hour12: false })
