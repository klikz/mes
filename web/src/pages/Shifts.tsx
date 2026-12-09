import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, type Schedule, type ShiftDef } from '../api'
import { useAuth } from '../auth'
import { Badge, Button, Card, ErrorMsg, Field, Input, Loading, Modal, PageHeader } from '../components/ui'

interface Resp {
  schedules: Schedule[]
  current: { name: string; plan_date: string } | null
  today: string
}

const tone = { past: 'gray', current: 'green', upcoming: 'blue' } as const
const label = { past: "O'tgan", current: 'Amaldagi', upcoming: 'Kelgusi' } as const

export default function Shifts() {
  const { can } = useAuth()
  const manage = can('shifts', 'manage')
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['shifts'], queryFn: () => get<Resp>('/shifts') })
  const [editing, setEditing] = useState<{ effective_from: string; shifts: ShiftDef[] } | null>(null)
  const [error, setError] = useState<string | null>(null)

  const refresh = () => qc.invalidateQueries({ queryKey: ['shifts'] })
  const save = useMutation({
    mutationFn: (v: { effective_from: string; shifts: ShiftDef[] }) => post('/shifts/schedule', v),
    onSuccess: () => {
      setEditing(null)
      refresh()
    },
    onError: (e: any) => setError(e.message),
  })
  const remove = useMutation({
    mutationFn: (date: string) => del(`/shifts/schedule/${date}`),
    onSuccess: refresh,
    onError: (e: any) => alert(e.message),
  })

  if (q.isLoading || !q.data) return <Loading />
  const { schedules, today } = q.data
  const latest = schedules.filter((s) => s.status === 'current')[0] ?? schedules[schedules.length - 1]

  const startNew = () => {
    setError(null)
    const t = new Date(today)
    t.setDate(t.getDate() + 1)
    setEditing({
      effective_from: t.toISOString().slice(0, 10),
      shifts: (latest?.shifts ?? []).map((s) => ({ ...s })),
    })
  }

  const setShift = (i: number, patch: Partial<ShiftDef>) =>
    setEditing((e) => e && { ...e, shifts: e.shifts.map((s, j) => (j === i ? { ...s, ...patch } : s)) })

  return (
    <div>
      <PageHeader title="Smenalar" actions={manage && <Button onClick={startNew}>+ Yangi jadval</Button>} />
      <p className="mb-4 max-w-2xl text-sm text-slate-500">
        Smenalar bo'shliqsiz ketma-ket bo'lishi kerak. Yangi jadval faqat kelajakdagi sanadan kuchga kiradi. Tungi smenaning reja sanasi — uning boshlangan sanasi.
      </p>
      <div className="space-y-3">
        {[...schedules].reverse().map((s) => (
          <Card key={s.effective_from} className="p-4">
            <div className="mb-2 flex items-center justify-between">
              <div className="flex items-center gap-2">
                <span className="font-semibold">{s.effective_from} dan</span>
                <Badge tone={tone[s.status]}>{label[s.status]}</Badge>
              </div>
              {manage && s.status === 'upcoming' && (
                <Button variant="ghost" onClick={() => confirm('Kelgusi jadvalni bekor qilasizmi?') && remove.mutate(s.effective_from)}>
                  Bekor qilish
                </Button>
              )}
            </div>
            <div className="flex flex-wrap gap-3">
              {s.shifts.map((d) => (
                <div key={d.shift_no} className="rounded-md border border-slate-200 px-3 py-2 text-sm dark:border-slate-700">
                  <div className="font-medium">{d.name}</div>
                  <div className="text-slate-500">
                    {d.start} – {d.end}
                  </div>
                </div>
              ))}
            </div>
          </Card>
        ))}
      </div>

      {editing && (
        <Modal title="Yangi smena jadvali" onClose={() => setEditing(null)}>
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault()
              setError(null)
              save.mutate(editing)
            }}
          >
            <Field label="Kuchga kirish sanasi" hint="Faqat kelajakdagi sana">
              <Input type="date" min={today} value={editing.effective_from} onChange={(e) => setEditing({ ...editing, effective_from: e.target.value })} />
            </Field>
            {editing.shifts.map((s, i) => (
              <div key={i} className="grid grid-cols-[1fr_auto_auto] items-end gap-2">
                <Field label={`${s.shift_no}-smena nomi`}>
                  <Input value={s.name} onChange={(e) => setShift(i, { name: e.target.value })} />
                </Field>
                <Field label="Boshlanishi">
                  <Input type="time" value={s.start} onChange={(e) => setShift(i, { start: e.target.value })} />
                </Field>
                <Field label="Tugashi">
                  <Input type="time" value={s.end} onChange={(e) => setShift(i, { end: e.target.value })} />
                </Field>
              </div>
            ))}
            <div className="flex gap-2">
              <Button
                type="button"
                variant="secondary"
                onClick={() =>
                  setEditing({
                    ...editing,
                    shifts: [...editing.shifts, { shift_no: editing.shifts.length + 1, name: `${editing.shifts.length + 1}-smena`, start: '00:00', end: '00:00' }],
                  })
                }
              >
                + Smena qo'shish
              </Button>
              {editing.shifts.length > 2 && (
                <Button type="button" variant="ghost" onClick={() => setEditing({ ...editing, shifts: editing.shifts.slice(0, -1) })}>
                  Oxirgisini olib tashlash
                </Button>
              )}
            </div>
            <ErrorMsg error={error} />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="secondary" onClick={() => setEditing(null)}>
                Bekor qilish
              </Button>
              <Button type="submit" disabled={save.isPending}>
                Saqlash
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}
