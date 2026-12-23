import { useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, put, upload, type Level, type PermDef, type User, type UserFace } from '../api'
import { useAuth } from '../auth'
import { Badge, Button, Checkbox, ErrorMsg, Field, Input, Loading, Modal, PageHeader, Select, Table, Td } from '../components/ui'

type Form = {
  id?: number
  login: string
  password: string
  first_name: string
  last_name: string
  phone: string
  is_active: boolean
  perms: Record<string, Level | ''>
  line_ids: number[]
}

const empty: Form = { login: '', password: '', first_name: '', last_name: '', phone: '', is_active: true, perms: {}, line_ids: [] }

export default function Users() {
  const { can, me } = useAuth()
  const manage = can('users', 'manage')
  const qc = useQueryClient()
  const users = useQuery({ queryKey: ['users'], queryFn: () => get<User[]>('/users') })
  const defs = useQuery({ queryKey: ['perm-defs'], queryFn: () => get<PermDef[]>('/meta/permissions') })
  const lines = useQuery({ queryKey: ['meta-lines'], queryFn: () => get<{ id: number; code: string; name: string }[]>('/meta/lines') })
  const [form, setForm] = useState<Form | null>(null)
  const [facesUser, setFacesUser] = useState<User | null>(null)
  const [error, setError] = useState<string | null>(null)

  const save = useMutation({
    mutationFn: (f: Form) => {
      const permissions = Object.entries(f.perms)
        .filter(([, v]) => v)
        .map(([key, level]) => ({ key, level }))
      const body: any = {
        first_name: f.first_name,
        last_name: f.last_name,
        phone: f.phone,
        is_active: f.is_active,
        permissions,
        line_ids: f.line_ids,
      }
      if (f.password) body.password = f.password
      if (f.id) return put(`/users/${f.id}`, body)
      return post('/users', { ...body, login: f.login })
    },
    onSuccess: () => {
      setForm(null)
      qc.invalidateQueries({ queryKey: ['users'] })
    },
    onError: (e: any) => setError(e.message),
  })

  const edit = (u: User) => {
    setError(null)
    const perms: Record<string, Level | ''> = {}
    u.permissions.forEach((p) => (perms[p.key] = p.level))
    setForm({ id: u.id, login: u.login, password: '', first_name: u.first_name, last_name: u.last_name, phone: u.phone, is_active: u.is_active, perms, line_ids: [...u.line_ids] })
  }

  if (users.isLoading || !users.data || !defs.data) return <Loading />
  const groups = [...new Set(defs.data.map((d) => d.group))]
  const lineName = (id: number) => lines.data?.find((l) => l.id === id)?.code ?? '#' + id

  return (
    <div>
      <PageHeader title="Foydalanuvchilar" actions={manage && <Button onClick={() => { setError(null); setForm(empty) }}>+ Foydalanuvchi qo'shish</Button>} />
      <Table head={['Login', 'Ism', 'Telefon', 'Liniyalar', 'Oxirgi kirish', 'Holati', '']}>
        {users.data.map((u) => (
          <tr key={u.id} className={u.is_active ? '' : 'opacity-60'}>
            <Td className="font-mono">{u.login}</Td>
            <Td>
              {u.display_name} {u.is_superadmin && <Badge tone="blue">Superadmin</Badge>}
            </Td>
            <Td>{u.phone}</Td>
            <Td>{u.line_ids.map(lineName).join(', ')}</Td>
            <Td className="text-slate-500">{u.last_login_at ? new Date(u.last_login_at).toLocaleString('uz') : '—'}</Td>
            <Td>{u.is_active ? <Badge tone="green">Faol</Badge> : <Badge tone="red">Bloklangan</Badge>}</Td>
            <Td className="text-right">
              <div className="flex justify-end gap-2">
                {manage && (
                  <Button variant="secondary" onClick={() => setFacesUser(u)}>
                    Yuz rasmlari
                  </Button>
                )}
                {manage && !u.is_superadmin && (
                  <Button variant="secondary" onClick={() => edit(u)}>
                    Tahrirlash
                  </Button>
                )}
              </div>
            </Td>
          </tr>
        ))}
      </Table>

      {form && (
        <Modal title={form.id ? 'Foydalanuvchini tahrirlash' : "Foydalanuvchi qo'shish"} onClose={() => setForm(null)} wide>
          <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); setError(null); save.mutate(form) }}>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Login" hint="Faqat lotin harf va raqam">
                <Input value={form.login} disabled={!!form.id} onChange={(e) => setForm({ ...form, login: e.target.value })} autoFocus={!form.id} />
              </Field>
              <Field label={form.id ? 'Yangi parol' : 'Parol'} hint={form.id ? "O'zgartirmaslik uchun bo'sh qoldiring" : 'Kamida 6 belgi'}>
                <Input type="text" autoComplete="off" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} />
              </Field>
              <Field label="Ism">
                <Input value={form.first_name} onChange={(e) => setForm({ ...form, first_name: e.target.value })} />
              </Field>
              <Field label="Familiya">
                <Input value={form.last_name} onChange={(e) => setForm({ ...form, last_name: e.target.value })} />
              </Field>
              <Field label="Telefon (ixtiyoriy)">
                <Input value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} />
              </Field>
              <div className="flex items-end pb-1.5">
                <Checkbox label="Faol (bloklanmagan)" checked={form.is_active} disabled={form.id === me?.id} onChange={(v) => setForm({ ...form, is_active: v })} />
              </div>
            </div>

            <div>
              <div className="mb-2 text-sm font-semibold">Huquqlar</div>
              <div className="space-y-3 rounded-md border border-slate-200 p-3 dark:border-slate-700">
                {groups.map((g) => (
                  <div key={g}>
                    <div className="mb-1 text-xs font-semibold uppercase text-slate-400">{g}</div>
                    <div className="grid grid-cols-2 gap-x-6 gap-y-1">
                      {defs.data!.filter((d) => d.group === g).map((d) => {
                        const allowed = can(d.key, d.kind === 'action' ? 'manage' : 'view')
                        return d.kind === 'action' ? (
                          <Checkbox
                            key={d.key}
                            label={d.label}
                            disabled={!allowed}
                            checked={form.perms[d.key] === 'manage'}
                            onChange={(v) => setForm({ ...form, perms: { ...form.perms, [d.key]: v ? 'manage' : '' } })}
                          />
                        ) : (
                          <div key={d.key} className="flex items-center justify-between gap-2 text-sm">
                            <span>{d.label}</span>
                            <Select
                              className="!w-36"
                              disabled={!allowed}
                              value={form.perms[d.key] ?? ''}
                              onChange={(e) => setForm({ ...form, perms: { ...form.perms, [d.key]: e.target.value as Level | '' } })}
                            >
                              <option value="">Yo'q</option>
                              <option value="view">Ko'rish</option>
                              <option value="manage" disabled={!can(d.key, 'manage')}>Boshqarish</option>
                            </Select>
                          </div>
                        )
                      })}
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <div>
              <div className="mb-2 text-sm font-semibold">Operator liniyalari</div>
              <div className="flex flex-wrap gap-x-5 gap-y-1 rounded-md border border-slate-200 p-3 dark:border-slate-700">
                {lines.data?.map((l) => (
                  <Checkbox
                    key={l.id}
                    label={`${l.code} — ${l.name}`}
                    checked={form.line_ids.includes(l.id)}
                    onChange={(v) => setForm({ ...form, line_ids: v ? [...form.line_ids, l.id] : form.line_ids.filter((x) => x !== l.id) })}
                  />
                ))}
                {lines.data?.length === 0 && <span className="text-sm text-slate-500">Faol liniyalar yo'q</span>}
              </div>
            </div>

            <ErrorMsg error={error} />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="secondary" onClick={() => setForm(null)}>Bekor qilish</Button>
              <Button type="submit" disabled={save.isPending}>Saqlash</Button>
            </div>
          </form>
        </Modal>
      )}

      {facesUser && <FacesModal user={facesUser} onClose={() => setFacesUser(null)} />}
    </div>
  )
}

function qualityLabel(q: UserFace['quality']): { tone: 'green' | 'amber'; text: string } {
  if (q?.pass) return { tone: 'green', text: `Yaxshi (ball: ${q.score.toFixed(2)})` }
  const reason = q?.reasons?.length ? q.reasons.join('; ') : 'Sifat past'
  return { tone: 'amber', text: reason }
}

function FacesModal({ user, onClose }: { user: User; onClose: () => void }) {
  const qc = useQueryClient()
  const facesQ = useQuery({
    queryKey: ['user-faces', user.id],
    queryFn: () => get<{ faces: UserFace[]; max: number }>(`/users/${user.id}/faces`),
  })
  const [uploading, setUploading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const fileRef = useRef<HTMLInputElement>(null)

  const doUpload = async (file: File) => {
    setError(null)
    setUploading(true)
    try {
      await upload(`/users/${user.id}/faces`, file)
      qc.invalidateQueries({ queryKey: ['user-faces', user.id] })
    } catch (e: any) {
      setError(e.message)
    } finally {
      setUploading(false)
      if (fileRef.current) fileRef.current.value = ''
    }
  }

  const doDelete = async (f: UserFace) => {
    if (!window.confirm(`Rasm #${f.id} ni o'chirishni tasdiqlaysizmi?`)) return
    setError(null)
    try {
      await del(`/users/${user.id}/faces/${f.id}`)
      qc.invalidateQueries({ queryKey: ['user-faces', user.id] })
    } catch (e: any) {
      setError(e.message)
    }
  }

  const faces = facesQ.data?.faces ?? []
  const max = facesQ.data?.max ?? 5
  const full = faces.length >= max

  return (
    <Modal title={`Yuz rasmlari — ${user.display_name}`} onClose={onClose}>
      <div className="space-y-4">
        <div className="flex items-center justify-between">
          <div className="text-sm text-slate-500">
            {facesQ.isLoading ? 'Yuklanmoqda…' : `${faces.length} / ${max} ta rasm`}
          </div>
          <div className="flex items-center gap-2">
            <input
              ref={fileRef}
              type="file"
              accept="image/jpeg,image/png"
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0]
                if (f) doUpload(f)
              }}
            />
            <Button disabled={uploading || full || facesQ.isLoading} onClick={() => fileRef.current?.click()}>
              {uploading ? 'Yuklanmoqda…' : "Rasm qo'shish"}
            </Button>
          </div>
        </div>

        {full && (
          <div className="rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-700 dark:bg-amber-900/30 dark:text-amber-300">
            Maksimal {max} ta rasm qo'shilgan — yangi rasm qo'shish uchun avval birtasini o'chiring.
          </div>
        )}

        {facesQ.isLoading ? (
          <Loading />
        ) : faces.length === 0 ? (
          <div className="text-sm text-slate-500">Hozircha yuz rasmlari yo'q</div>
        ) : (
          <div className="divide-y divide-slate-100 rounded-md border border-slate-200 dark:divide-slate-800 dark:border-slate-700">
            {faces.map((f) => {
              const q = qualityLabel(f.quality)
              return (
                <div key={f.id} className="flex items-center justify-between gap-3 px-3 py-2">
                  <div className="min-w-0">
                    <div className="text-sm font-medium">Rasm #{f.id}</div>
                    <div className="text-xs text-slate-500">
                      Qo'shilgan: {new Date(f.created_at).toLocaleString('uz')}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge tone={q.tone}>{q.text}</Badge>
                    <Button variant="danger" disabled={uploading} onClick={() => doDelete(f)}>
                      O'chirish
                    </Button>
                  </div>
                </div>
              )
            })}
          </div>
        )}

        <ErrorMsg error={error} />

        <div className="flex justify-end">
          <Button variant="secondary" onClick={onClose}>
            Yopish
          </Button>
        </div>
      </div>
    </Modal>
  )
}
