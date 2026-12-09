import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, put, type Category, type Reason } from '../api'
import { useAuth } from '../auth'
import { Badge, Button, Card, Checkbox, ErrorMsg, Field, Input, Loading, Modal, PageHeader, Select } from '../components/ui'

type CatForm = { id?: number; name: string; sort_order: number }
type ReasonForm = { id?: number; category_id: number; name: string; kind: 'planned' | 'unplanned'; comment_required: boolean; requires_fault: boolean; is_active: boolean; sort_order: number }

export default function DowntimeReasons() {
  const { can } = useAuth()
  const manage = can('downtime-reasons', 'manage')
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['downtime-cats'], queryFn: () => get<Category[]>('/downtime/categories') })
  const [cat, setCat] = useState<CatForm | null>(null)
  const [reason, setReason] = useState<ReasonForm | null>(null)
  const [error, setError] = useState<string | null>(null)

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['downtime-cats'] })
    qc.invalidateQueries({ queryKey: ['meta-reasons'] })
  }
  const saveCat = useMutation({
    mutationFn: (f: CatForm) => (f.id ? put(`/downtime/categories/${f.id}`, f) : post('/downtime/categories', f)),
    onSuccess: () => {
      setCat(null)
      refresh()
    },
    onError: (e: any) => setError(e.message),
  })
  const saveReason = useMutation({
    mutationFn: (f: ReasonForm) => (f.id ? put(`/downtime/reasons/${f.id}`, f) : post('/downtime/reasons', f)),
    onSuccess: () => {
      setReason(null)
      refresh()
    },
    onError: (e: any) => setError(e.message),
  })
  const removeReason = async (r: Reason) => {
    if (!confirm(`"${r.name}" sababini o'chirasizmi?`)) return
    try {
      await del(`/downtime/reasons/${r.id}`)
      refresh()
    } catch (e: any) {
      alert(e.message)
    }
  }
  const removeCat = async (c: Category) => {
    if (!confirm(`"${c.name}" toifasini o'chirasizmi?`)) return
    try {
      await del(`/downtime/categories/${c.id}`)
      refresh()
    } catch (e: any) {
      alert(e.message)
    }
  }

  if (q.isLoading || !q.data) return <Loading />
  return (
    <div>
      <PageHeader
        title="To'xtalish sabablari"
        actions={manage && <Button onClick={() => { setError(null); setCat({ name: '', sort_order: 0 }) }}>+ Toifa qo'shish</Button>}
      />
      <div className="space-y-4">
        {q.data.map((c) => (
          <Card key={c.id} className="overflow-hidden">
            <div className="flex items-center justify-between border-b border-slate-200 bg-slate-50 px-4 py-2 dark:border-slate-800 dark:bg-slate-800/50">
              <span className="font-semibold">{c.name}</span>
              {manage && (
                <div className="flex gap-2">
                  <Button
                    variant="secondary"
                    onClick={() => { setError(null); setReason({ category_id: c.id, name: '', kind: 'unplanned', comment_required: false, requires_fault: false, is_active: true, sort_order: 0 }) }}
                  >
                    + Sabab
                  </Button>
                  <Button variant="ghost" onClick={() => { setError(null); setCat({ id: c.id, name: c.name, sort_order: c.sort_order }) }}>
                    Tahrirlash
                  </Button>
                  {c.reasons.length === 0 && (
                    <Button variant="ghost" onClick={() => removeCat(c)}>
                      O'chirish
                    </Button>
                  )}
                </div>
              )}
            </div>
            <ul className="divide-y divide-slate-100 dark:divide-slate-800">
              {c.reasons.map((r) => (
                <li key={r.id} className={'flex items-center justify-between px-4 py-2 text-sm ' + (r.is_active ? '' : 'opacity-50')}>
                  <div className="flex items-center gap-2">
                    <span>{r.name}</span>
                    <Badge tone={r.kind === 'planned' ? 'blue' : 'amber'}>{r.kind === 'planned' ? 'Rejalashtirilgan' : 'Rejalashtirilmagan'}</Badge>
                    {r.comment_required && <Badge>Izoh majburiy</Badge>}
                    {r.requires_fault && <Badge tone="red">Nosozlik va yechim</Badge>}
                    {r.is_system && <Badge tone="gray">Tizim</Badge>}
                    {!r.is_active && <Badge tone="red">Faol emas</Badge>}
                  </div>
                  {manage && !r.is_system && (
                    <div className="flex gap-1">
                      <Button variant="ghost" onClick={() => { setError(null); setReason({ ...r }) }}>
                        Tahrirlash
                      </Button>
                      <Button variant="ghost" onClick={() => removeReason(r)}>
                        O'chirish
                      </Button>
                    </div>
                  )}
                </li>
              ))}
              {c.reasons.length === 0 && <li className="px-4 py-2 text-sm text-slate-500">Sabablar yo'q</li>}
            </ul>
          </Card>
        ))}
      </div>

      {cat && (
        <Modal title={cat.id ? 'Toifani tahrirlash' : "Toifa qo'shish"} onClose={() => setCat(null)}>
          <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); setError(null); saveCat.mutate(cat) }}>
            <Field label="Nomi">
              <Input value={cat.name} onChange={(e) => setCat({ ...cat, name: e.target.value })} autoFocus />
            </Field>
            <Field label="Tartib raqami">
              <Input type="number" value={cat.sort_order} onChange={(e) => setCat({ ...cat, sort_order: Number(e.target.value) })} />
            </Field>
            <ErrorMsg error={error} />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="secondary" onClick={() => setCat(null)}>Bekor qilish</Button>
              <Button type="submit" disabled={saveCat.isPending}>Saqlash</Button>
            </div>
          </form>
        </Modal>
      )}

      {reason && (
        <Modal title={reason.id ? 'Sababni tahrirlash' : "Sabab qo'shish"} onClose={() => setReason(null)}>
          <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); setError(null); saveReason.mutate(reason) }}>
            <Field label="Toifa">
              <Select value={reason.category_id} onChange={(e) => setReason({ ...reason, category_id: Number(e.target.value) })}>
                {q.data.map((c) => (
                  <option key={c.id} value={c.id}>{c.name}</option>
                ))}
              </Select>
            </Field>
            <Field label="Nomi">
              <Input value={reason.name} onChange={(e) => setReason({ ...reason, name: e.target.value })} autoFocus />
            </Field>
            <Field label="Turi">
              <Select value={reason.kind} onChange={(e) => setReason({ ...reason, kind: e.target.value as any })}>
                <option value="unplanned">Rejalashtirilmagan</option>
                <option value="planned">Rejalashtirilgan</option>
              </Select>
            </Field>
            <Field label="Tartib raqami">
              <Input type="number" value={reason.sort_order} onChange={(e) => setReason({ ...reason, sort_order: Number(e.target.value) })} />
            </Field>
            <div className="flex gap-4">
              <Checkbox label="Izoh majburiy" checked={reason.comment_required} onChange={(v) => setReason({ ...reason, comment_required: v })} />
              <Checkbox label="Faol" checked={reason.is_active} onChange={(v) => setReason({ ...reason, is_active: v })} />
            </div>
            <label className="flex cursor-pointer items-start gap-3 rounded-lg border border-red-200 bg-red-50 p-3 text-sm dark:border-red-900 dark:bg-red-950/30">
              <input type="checkbox" className="mt-1 h-4 w-4" checked={reason.requires_fault} onChange={(e) => setReason({ ...reason, requires_fault: e.target.checked })} />
              <span>
                <b>Nosozlik va yechim kiritiladi</b>
                <span className="block text-slate-600 dark:text-slate-400">
                  To'xtatishda operator nosozlik turini tanlaydi, ishga tushirishda esa uni qanday bartaraf etganini yozadi.
                </span>
              </span>
            </label>
            <ErrorMsg error={error} />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="secondary" onClick={() => setReason(null)}>Bekor qilish</Button>
              <Button type="submit" disabled={saveReason.isPending}>Saqlash</Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}
