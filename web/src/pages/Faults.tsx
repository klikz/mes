import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { get, post, put } from '../api'
import { useAuth } from '../auth'
import { Badge, Button, Card, ErrorMsg, Field, Input, Loading, Modal, PageHeader } from '../components/ui'

interface Solution {
  text: string
  count: number
  last_at: string
}
interface Fault {
  id: number
  name: string
  is_active: boolean
  uses: number
  last_used: string | null
  unresolved: number
  solutions: Solution[]
}

const fmtDate = (s: string | null) => (s ? new Date(s).toLocaleString('uz-UZ', { dateStyle: 'short', timeStyle: 'short' }) : '—')

export default function Faults() {
  const { can } = useAuth()
  const manage = can('downtime-reasons', 'manage')
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['faults'], queryFn: () => get<Fault[]>('/downtime/faults') })
  const [edit, setEdit] = useState<{ id?: number; name: string; is_active: boolean } | null>(null)
  const [open, setOpen] = useState<number | null>(null)
  const [showHidden, setShowHidden] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const save = useMutation({
    mutationFn: (f: { id?: number; name: string; is_active: boolean }) => (f.id ? put(`/downtime/faults/${f.id}`, f) : post('/downtime/faults', f)),
    onSuccess: () => {
      setEdit(null)
      qc.invalidateQueries({ queryKey: ['faults'] })
    },
    onError: (e: any) => setError(e.message),
  })

  if (q.isLoading || !q.data) return <Loading />
  const list = q.data.filter((f) => showHidden || f.is_active)
  const hidden = q.data.length - q.data.filter((f) => f.is_active).length

  return (
    <div>
      <PageHeader
        title="Nosozliklar"
        actions={manage && <Button onClick={() => { setError(null); setEdit({ name: '', is_active: true }) }}>+ Nosozlik qo'shish</Button>}
      />
      <p className="mb-4 max-w-3xl text-sm text-slate-600 dark:text-slate-400">
        Operatorlar uskuna to'xtaganda nosozlik turini shu ro'yxatdan tanlaydi (yoki yangisini yozadi). Ishga tushirishda kiritilgan yechimlar
        shu yerda to'planadi va keyingi safar operatorga tavsiya sifatida ko'rsatiladi.
      </p>
      {hidden > 0 && (
        <label className="mb-3 flex items-center gap-2 text-sm">
          <input type="checkbox" checked={showHidden} onChange={(e) => setShowHidden(e.target.checked)} />
          Yashirilganlarni ko'rsatish ({hidden})
        </label>
      )}
      <div className="space-y-3">
        {list.map((f) => (
          <Card key={f.id} className={'overflow-hidden ' + (f.is_active ? '' : 'opacity-60')}>
            <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
              <div>
                <div className="flex items-center gap-2">
                  <span className="font-semibold">{f.name}</span>
                  {!f.is_active && <Badge tone="red">Yashirilgan</Badge>}
                  {f.unresolved > 0 && <Badge tone="amber">{f.unresolved} ta yechimsiz</Badge>}
                </div>
                <div className="mt-0.5 text-xs text-slate-500">
                  {f.uses} marta · oxirgisi: {fmtDate(f.last_used)}
                </div>
              </div>
              <div className="flex gap-2">
                {f.solutions.length > 0 && (
                  <Button variant="secondary" onClick={() => setOpen(open === f.id ? null : f.id)}>
                    {open === f.id ? 'Yashirish' : `Yechimlar (${f.solutions.length})`}
                  </Button>
                )}
                {manage && (
                  <Button variant="ghost" onClick={() => { setError(null); setEdit({ id: f.id, name: f.name, is_active: f.is_active }) }}>
                    Tahrirlash
                  </Button>
                )}
              </div>
            </div>
            {open === f.id && (
              <ul className="divide-y divide-slate-100 border-t border-slate-200 bg-emerald-50/50 dark:divide-slate-800 dark:border-slate-800 dark:bg-emerald-950/10">
                {f.solutions.map((s, i) => (
                  <li key={i} className="flex items-start justify-between gap-3 px-4 py-2 text-sm">
                    <span>✔ {s.text}</span>
                    <span className="shrink-0 text-xs text-slate-500">
                      {s.count} marta · {fmtDate(s.last_at)}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        ))}
        {list.length === 0 && <Card className="p-6 text-sm text-slate-500">Hali nosozlik kiritilmagan. Operator birinchi nosozlikni to'xtatishda yozadi.</Card>}
      </div>

      {edit && (
        <Modal title={edit.id ? 'Nosozlikni tahrirlash' : "Nosozlik qo'shish"} onClose={() => setEdit(null)}>
          <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); setError(null); save.mutate(edit) }}>
            <Field label="Nomi" hint="Masalan: Motor qizishi, Datchik ishlamayapti">
              <Input value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} autoFocus />
            </Field>
            {edit.id && (
              <label className="flex items-center gap-2 text-sm">
                <input type="checkbox" checked={!edit.is_active} onChange={(e) => setEdit({ ...edit, is_active: !e.target.checked })} />
                Operator ro'yxatidan yashirish (tarix saqlanadi)
              </label>
            )}
            <ErrorMsg error={error} />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="secondary" onClick={() => setEdit(null)}>Bekor qilish</Button>
              <Button type="submit" disabled={save.isPending}>Saqlash</Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}
