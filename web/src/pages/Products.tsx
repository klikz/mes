import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, del, download, get, post, put, type Product } from '../api'
import ImportDialog from '../components/ImportDialog'
import { useAuth } from '../auth'
import { Badge, Button, Checkbox, ErrorMsg, Field, Input, Loading, Modal, PageHeader, Table, Td } from '../components/ui'

type Form = { id?: number; name: string; prefix: string; index1: string; index2: string; comment: string; has_labels?: boolean }
const empty: Form = { name: '', prefix: '', index1: '', index2: '', comment: '' }
const PAGE = 100

interface ImportResult {
  rows: { row: number; action: 'create' | 'update' | 'error'; prefix: string; name: string; error?: string }[]
  created: number
  updated: number
  errors: number
  applied: boolean
}

export default function Products() {
  const { can } = useAuth()
  const manage = can('products', 'manage')
  const qc = useQueryClient()
  const [search, setSearch] = useState('')
  const [showDeleted, setShowDeleted] = useState(false)
  const [offset, setOffset] = useState(0)
  const [form, setForm] = useState<Form | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [importing, setImporting] = useState(false)

  const q = useQuery({
    queryKey: ['products', search, showDeleted, offset],
    queryFn: () =>
      get<{ items: Product[]; total: number }>(
        `/products?q=${encodeURIComponent(search)}&limit=${PAGE}&offset=${offset}${showDeleted ? '&include_deleted=1' : ''}`,
      ),
    placeholderData: (prev) => prev,
  })

  const refresh = () => qc.invalidateQueries({ queryKey: ['products'] })
  const save = useMutation({
    mutationFn: (f: Form) => (f.id ? put(`/products/${f.id}`, f) : post('/products', f)),
    onSuccess: () => {
      setForm(null)
      refresh()
    },
    onError: (e: any) => setError(e.message),
  })

  const remove = async (p: Product) => {
    if (!confirm(`"${p.name}" modelini o'chirasizmi? Qayta tiklab bo'lmaydi.`)) return
    try {
      await del(`/products/${p.id}`)
    } catch (e) {
      if (e instanceof ApiError && e.data?.needs_force) {
        if (!confirm(`${e.message} (${e.data.plan_items} ta qator). Davom etasizmi?`)) return
        try {
          await del(`/products/${p.id}?force=1`)
        } catch (e2: any) {
          alert(e2.message)
          return
        }
      } else {
        alert((e as Error).message)
        return
      }
    }
    refresh()
  }

  const data = q.data
  return (
    <div>
      <PageHeader
        title="Modellar"
        actions={
          <>
            <Input placeholder="Prefiks yoki nom bo'yicha qidirish" value={search} onChange={(e) => { setSearch(e.target.value); setOffset(0) }} className="w-64" />
            <Checkbox label="O'chirilganlar" checked={showDeleted} onChange={(v) => { setShowDeleted(v); setOffset(0) }} />
            <Button variant="secondary" onClick={() => download(`/products/export?q=${encodeURIComponent(search)}${showDeleted ? '&include_deleted=1' : ''}`, 'modellar.xlsx').catch((e) => alert(e.message))}>
              Excel'ga eksport
            </Button>
            {manage && (
              <Button variant="secondary" onClick={() => setImporting(true)}>
                Excel'dan import
              </Button>
            )}
            {manage && <Button onClick={() => { setError(null); setForm(empty) }}>+ Model qo'shish</Button>}
          </>
        }
      />
      {!data ? (
        <Loading />
      ) : (
        <>
          <Table head={['Prefiks', 'Nomi', 'Indeks 1', 'Indeks 2', 'Izoh', '']}>
            {data.items.map((p) => (
              <tr key={p.id} className={p.deleted_at ? 'opacity-50' : ''}>
                <Td className="font-mono">{p.deleted_at ? <Badge tone="red">O'chirilgan</Badge> : p.prefix}</Td>
                <Td>{p.name}</Td>
                <Td>{p.index1}</Td>
                <Td>{p.index2}</Td>
                <Td className="max-w-xs truncate text-slate-500">{p.comment}</Td>
                <Td className="text-right">
                  {manage && !p.deleted_at && (
                    <div className="flex justify-end gap-2">
                      <Button variant="secondary" onClick={() => { setError(null); setForm({ ...p }) }}>
                        Tahrirlash
                      </Button>
                      <Button variant="ghost" onClick={() => remove(p)}>
                        O'chirish
                      </Button>
                    </div>
                  )}
                </Td>
              </tr>
            ))}
            {data.items.length === 0 && (
              <tr>
                <Td className="text-slate-500">Modellar topilmadi</Td>
              </tr>
            )}
          </Table>
          <div className="mt-3 flex items-center justify-between text-sm text-slate-500">
            <span>
              Jami: {data.total}
            </span>
            <div className="flex gap-2">
              <Button variant="secondary" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE))}>
                ← Oldingi
              </Button>
              <Button variant="secondary" disabled={offset + PAGE >= data.total} onClick={() => setOffset(offset + PAGE)}>
                Keyingi →
              </Button>
            </div>
          </div>
        </>
      )}

      {importing && (
        <ImportDialog<ImportResult>
          title="Modellarni Excel'dan import qilish"
          url="/products/import"
          hint={
            <>
              Ustunlar: <code>name, prefix, index1, index2, comment</code>. Prefiks bo'yicha: bor bo'lsa yangilanadi, yo'q bo'lsa yaratiladi.{' '}
              <button className="text-blue-600 underline" onClick={() => download('/products/import-template', 'modellar_shablon.xlsx').catch((e) => alert(e.message))}>
                Shablonni yuklab olish
              </button>
            </>
          }
          canApply={(r) => r.errors === 0 && r.created + r.updated > 0}
          onClose={() => setImporting(false)}
          onApplied={() => qc.invalidateQueries({ queryKey: ['products'] })}
          render={(r) => (
            <div className="space-y-2">
              <div>
                Yangi: <b>{r.created}</b>, yangilanadi: <b>{r.updated}</b>, xato: <b>{r.errors}</b>
                {r.applied && <span className="ml-2 font-semibold text-green-600">Qo'llandi</span>}
              </div>
              {r.rows.filter((x) => x.action === 'error').map((x) => (
                <div key={x.row} className="text-red-600">
                  {x.row}-qator ({x.prefix || '—'}): {x.error}
                </div>
              ))}
            </div>
          )}
        />
      )}

      {form && (
        <Modal title={form.id ? 'Modelni tahrirlash' : "Model qo'shish"} onClose={() => setForm(null)}>
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault()
              setError(null)
              save.mutate(form)
            }}
          >
            <Field label="Nomi">
              <Input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} autoFocus />
            </Field>
            <Field
              label="Prefiks"
              hint={form.has_labels ? "Label chop etilgani uchun prefiksni o'zgartirib bo'lmaydi" : 'Seriya raqamining boshi, har bir modelda noyob'}
            >
              <Input value={form.prefix} disabled={!!form.has_labels} onChange={(e) => setForm({ ...form, prefix: e.target.value })} />
            </Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Indeks 1">
                <Input value={form.index1} onChange={(e) => setForm({ ...form, index1: e.target.value })} />
              </Field>
              <Field label="Indeks 2">
                <Input value={form.index2} onChange={(e) => setForm({ ...form, index2: e.target.value })} />
              </Field>
            </div>
            <Field label="Izoh">
              <Input value={form.comment} onChange={(e) => setForm({ ...form, comment: e.target.value })} />
            </Field>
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
