import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, put, type LabelTemplate, type PrinterBinding } from '../api'
import { useAuth } from '../auth'
import { Badge, Button, ErrorMsg, Field, Loading, Modal, PageHeader, Select, Table, Td, Input } from '../components/ui'

interface WinPrinter {
  name: string
  is_default: boolean
  language: string
  driver: string
  reason: string
}
interface Form {
  id?: number
  line_id: number
  printer_name: string
  label_template_id: number
  print_language: 'tspl' | 'zpl'
}

export default function Printers() {
  const { can } = useAuth()
  const manage = can('printers', 'manage')
  const qc = useQueryClient()
  const list = useQuery({ queryKey: ['printers'], queryFn: () => get<PrinterBinding[]>('/printers') })
  const lines = useQuery({ queryKey: ['meta-lines'], queryFn: () => get<{ id: number; code: string; name: string }[]>('/meta/lines') })
  const templates = useQuery({ queryKey: ['label-templates'], queryFn: () => get<LabelTemplate[]>('/label-templates') })
  const [form, setForm] = useState<Form | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [info, setInfo] = useState<string | null>(null)
  const [testing, setTesting] = useState(false)
  const [manual, setManual] = useState(false)
  const win = useQuery({ queryKey: ['win-printers'], queryFn: () => get<{ printers: WinPrinter[] }>('/printers/windows'), enabled: form !== null, retry: false })

  const refresh = () => qc.invalidateQueries({ queryKey: ['printers'] })
  const save = useMutation({
    mutationFn: (f: Form) => (f.id ? put(`/printers/${f.id}`, f) : post('/printers', f)),
    onSuccess: () => {
      setForm(null)
      refresh()
    },
    onError: (e: any) => setError(e.message),
  })

  const test = async (path: string, body?: unknown) => {
    setTesting(true)
    setError(null)
    setInfo(null)
    try {
      await post(path, body)
      setInfo('Test label chop etishga yuborildi')
    } catch (e: any) {
      setError(e.message)
    } finally {
      setTesting(false)
    }
  }

  const open = (f: Form) => {
    setError(null)
    setInfo(null)
    setManual(false)
    setForm(f)
  }
  const pickPrinter = (name: string) => {
    const p = win.data?.printers.find((x) => x.name === name)
    const lang = p && (p.language === 'tspl' || p.language === 'zpl') ? p.language : form!.print_language
    setForm({ ...form!, printer_name: name, print_language: lang })
  }
  const detected = win.data?.printers.find((x) => x.name === form?.printer_name)

  if (list.isLoading) return <Loading />
  return (
    <div>
      <PageHeader
        title="Printerlar"
        actions={manage && <Button onClick={() => open({ line_id: lines.data?.[0]?.id ?? 0, printer_name: '', label_template_id: templates.data?.[0]?.id ?? 0, print_language: 'tspl' })}>+ Bog'lama qo'shish</Button>}
      />
      <p className="mb-3 max-w-3xl text-sm text-slate-500">
        Liniya → server kompyuteriga o'rnatilgan Windows printer → label shabloni. Bir liniyada bir nechta bog'lama bo'lishi mumkin (operator mobil ilovada tanlaydi),
        bitta printer esa bir nechta liniyaga ulanishi mumkin.
      </p>
      {error && !form && <div className="mb-3"><ErrorMsg error={error} /></div>}
      {info && !form && <div className="mb-3 rounded-md bg-green-50 px-3 py-2 text-sm text-green-700 dark:bg-green-900/30 dark:text-green-300">{info}</div>}
      <Table head={['Liniya', 'Printer', 'Shablon', 'Til', 'Holati', '']}>
        {list.data?.map((b) => (
          <tr key={b.id}>
            <Td>
              <span className="font-mono">{b.line_code}</span> <span className="text-slate-500">{b.line_name}</span>
            </Td>
            <Td>{b.printer_name}</Td>
            <Td>{b.label_template_name}</Td>
            <Td className="uppercase">{b.print_language}</Td>
            <Td>{b.found ? <Badge tone="green">Topildi</Badge> : <Badge tone="red">Topilmadi</Badge>}</Td>
            <Td className="text-right">
              {manage && (
                <div className="flex justify-end gap-2">
                  <Button variant="secondary" disabled={testing} onClick={() => test(`/printers/${b.id}/test`)}>
                    Test chop etish
                  </Button>
                  <Button variant="secondary" onClick={() => open({ id: b.id, line_id: b.line_id, printer_name: b.printer_name, label_template_id: b.label_template_id, print_language: b.print_language })}>
                    Tahrirlash
                  </Button>
                  <Button
                    variant="ghost"
                    onClick={async () => {
                      if (!confirm("Bog'lamani o'chirasizmi?")) return
                      try {
                        await del(`/printers/${b.id}`)
                        refresh()
                      } catch (e: any) {
                        alert(e.message)
                      }
                    }}
                  >
                    O'chirish
                  </Button>
                </div>
              )}
            </Td>
          </tr>
        ))}
        {list.data?.length === 0 && (
          <tr>
            <Td className="text-slate-500">Bog'lamalar yo'q</Td>
          </tr>
        )}
      </Table>

      {form && (
        <Modal title={form.id ? "Bog'lamani tahrirlash" : "Bog'lama qo'shish"} onClose={() => setForm(null)}>
          <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); setError(null); save.mutate(form) }}>
            <Field label="Liniya">
              <Select value={form.line_id} onChange={(e) => setForm({ ...form, line_id: Number(e.target.value) })}>
                {lines.data?.map((l) => (
                  <option key={l.id} value={l.id}>
                    {l.code} — {l.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Printer (serverdagi Windows printerlar)">
              {manual ? (
                <Input value={form.printer_name} onChange={(e) => setForm({ ...form, printer_name: e.target.value })} placeholder="Printer nomi" />
              ) : (
                <Select value={form.printer_name} onChange={(e) => pickPrinter(e.target.value)}>
                  <option value="">— tanlang —</option>
                  {win.data?.printers.map((p) => (
                    <option key={p.name} value={p.name}>
                      {p.name}
                      {p.language !== 'gdi' ? ` (${p.language.toUpperCase()})` : ''}
                    </option>
                  ))}
                  {form.printer_name && !win.data?.printers.some((p) => p.name === form.printer_name) && <option value={form.printer_name}>{form.printer_name} (topilmadi)</option>}
                </Select>
              )}
              <div className="mt-1 flex gap-3 text-xs">
                <button type="button" className="text-blue-600 underline" onClick={() => win.refetch()}>
                  Ro'yxatni yangilash
                </button>
                <button type="button" className="text-slate-500 underline" onClick={() => setManual(!manual)}>
                  {manual ? "Ro'yxatdan tanlash" : "Nomni qo'lda kiritish"}
                </button>
              </div>
              {win.isError && <div className="mt-1 text-xs text-red-600">{(win.error as Error).message}</div>}
              {detected && <div className="mt-1 text-xs text-slate-500">Drayver: {detected.driver || '—'} · aniqlangan til: {detected.language.toUpperCase()}</div>}
            </Field>
            <Field label="Label shabloni">
              <Select value={form.label_template_id} onChange={(e) => setForm({ ...form, label_template_id: Number(e.target.value) })}>
                {templates.data?.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name} ({t.width_mm}×{t.height_mm})
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Chop etish tili" hint="Gainscha GS-3405T PLUS uchun TSPL">
              <Select value={form.print_language} onChange={(e) => setForm({ ...form, print_language: e.target.value as any })}>
                <option value="tspl">TSPL</option>
                <option value="zpl">ZPL</option>
              </Select>
            </Field>
            <ErrorMsg error={error} />
            {info && <div className="rounded-md bg-green-50 px-3 py-2 text-sm text-green-700 dark:bg-green-900/30 dark:text-green-300">{info}</div>}
            <div className="flex justify-between gap-2">
              <Button
                type="button"
                variant="secondary"
                disabled={testing || !form.printer_name || !form.label_template_id}
                onClick={() => test('/printers/test', { printer_name: form.printer_name, label_template_id: form.label_template_id, print_language: form.print_language })}
              >
                {testing ? 'Yuborilmoqda…' : 'Test chop etish'}
              </Button>
              <div className="flex gap-2">
                <Button type="button" variant="secondary" onClick={() => setForm(null)}>
                  Bekor qilish
                </Button>
                <Button type="submit" disabled={save.isPending}>
                  Saqlash
                </Button>
              </div>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}
