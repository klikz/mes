import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { get, post, put, type Line } from '../api'
import { useAuth } from '../auth'
import { Badge, Button, Checkbox, ErrorMsg, Field, Input, Loading, Modal, PageHeader, Table, Td } from '../components/ui'

type Form = { id?: number; code: string; name: string; is_active: boolean; sort_order: number; note: string; min_downtime_seconds: number }
const empty: Form = { code: '', name: '', is_active: true, sort_order: 0, note: '', min_downtime_seconds: 0 }

export default function Lines() {
  const { can } = useAuth()
  const manage = can('lines', 'manage')
  const qc = useQueryClient()
  const [showArchived, setShowArchived] = useState(false)
  const [form, setForm] = useState<Form | null>(null)
  const [error, setError] = useState<string | null>(null)
  const q = useQuery({ queryKey: ['lines', showArchived], queryFn: () => get<Line[]>('/lines' + (showArchived ? '?include_archived=1' : '')) })

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['lines'] })
    qc.invalidateQueries({ queryKey: ['meta-lines'] })
  }
  const save = useMutation({
    mutationFn: (f: Form) => (f.id ? put(`/lines/${f.id}`, f) : post('/lines', f)),
    onSuccess: () => {
      setForm(null)
      refresh()
    },
    onError: (e: any) => setError(e.message),
  })
  const archive = useMutation({
    mutationFn: (id: number) => post(`/lines/${id}/archive`),
    onSuccess: refresh,
    onError: (e: any) => alert(e.message),
  })

  const open = (f: Form) => {
    setError(null)
    setForm(f)
  }

  if (q.isLoading) return <Loading />
  return (
    <div>
      <PageHeader
        title="Liniyalar"
        actions={
          <>
            <Checkbox label="Arxivdagilarni ko'rsatish" checked={showArchived} onChange={setShowArchived} />
            {manage && <Button onClick={() => open(empty)}>+ Liniya qo'shish</Button>}
          </>
        }
      />
      <Table head={['Kod', 'Nomi', 'Tartib', "Eng qisqa to'xtalish", 'Holati', '']}>
        {q.data?.map((l) => (
          <tr key={l.id} className={l.is_archived ? 'opacity-60' : ''}>
            <Td className="font-mono">{l.code}</Td>
            <Td>
              {l.name}
              {l.note && <div className="text-xs text-slate-500">{l.note}</div>}
            </Td>
            <Td>{l.sort_order}</Td>
            <Td>{l.min_downtime_seconds} s</Td>
            <Td>{l.is_archived ? <Badge>Arxivda</Badge> : l.is_active ? <Badge tone="green">Faol</Badge> : <Badge tone="amber">Faol emas</Badge>}</Td>
            <Td className="text-right">
              {manage && !l.is_archived && (
                <div className="flex justify-end gap-2">
                  <Button variant="secondary" onClick={() => open({ ...l })}>
                    Tahrirlash
                  </Button>
                  <Button
                    variant="ghost"
                    onClick={() => confirm(`"${l.name}" liniyasini arxivlaysizmi?`) && archive.mutate(l.id)}
                  >
                    Arxivlash
                  </Button>
                </div>
              )}
            </Td>
          </tr>
        ))}
        {q.data?.length === 0 && (
          <tr>
            <Td className="text-slate-500">Liniyalar yo'q</Td>
          </tr>
        )}
      </Table>

      {form && (
        <Modal title={form.id ? 'Liniyani tahrirlash' : "Liniya qo'shish"} onClose={() => setForm(null)}>
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault()
              setError(null)
              save.mutate(form)
            }}
          >
            <Field label="Kod" hint="Faqat lotin harf, raqam va tire (masalan L-01)">
              <Input value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value })} autoFocus />
            </Field>
            <Field label="Nomi">
              <Input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
            </Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Tartib raqami">
                <Input type="number" value={form.sort_order} onChange={(e) => setForm({ ...form, sort_order: Number(e.target.value) })} />
              </Field>
              <Field label="Eng qisqa to'xtalish (s)" hint="Bundan qisqa to'xtalishlar hisobga olinmaydi">
                <Input
                  type="number"
                  min={0}
                  value={form.min_downtime_seconds}
                  onChange={(e) => setForm({ ...form, min_downtime_seconds: Number(e.target.value) })}
                />
              </Field>
            </div>
            <Field label="Izoh">
              <Input value={form.note} onChange={(e) => setForm({ ...form, note: e.target.value })} />
            </Field>
            <Checkbox label="Faol" checked={form.is_active} onChange={(v) => setForm({ ...form, is_active: v })} />
            <ErrorMsg error={error} />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="secondary" onClick={() => setForm(null)}>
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
