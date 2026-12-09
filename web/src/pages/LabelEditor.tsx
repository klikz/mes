import { useCallback, useEffect, useRef, useState, type PointerEvent as RPointerEvent } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { get, post, postBlob, put, upload, type LabelElement, type LabelTemplate } from '../api'
import { useAuth } from '../auth'
import { Button, Card, Checkbox, ErrorMsg, Field, Input, Loading, Select } from '../components/ui'

interface BindingsResp {
  bindings: { group: string; key: string; label: string }[]
  date_formats: string[]
  fonts: string[]
}

const emptyTemplate: LabelTemplate = {
  name: '',
  width_mm: 50,
  height_mm: 30,
  dpi: 300,
  rotation_deg: 0,
  density: 8,
  speed: 4,
  gap_mm: 2,
  use_printer_defaults: false,
  size_only: false,
  definition: { version: 1, elements: [] },
}

const PALETTE: { type: LabelElement['type']; label: string }[] = [
  { type: 'text', label: 'Matn' },
  { type: 'barcode', label: 'Shtrix-kod' },
  { type: 'qrcode', label: 'QR-kod' },
  { type: 'datamatrix', label: 'DataMatrix' },
  { type: 'image', label: 'Rasm / logo' },
  { type: 'line', label: 'Chiziq' },
  { type: 'rect', label: 'Ramka' },
]

const TYPE_LABEL: Record<string, string> = Object.fromEntries(PALETTE.map((p) => [p.type, p.label]))

const snap = (v: number) => Math.round(v * 2) / 2 // 0.5 mm
const round1 = (v: number) => Math.round(v * 10) / 10
const newId = () => 'e' + Date.now().toString(36) + Math.random().toString(36).slice(2, 5)

function defaults(type: LabelElement['type']): LabelElement {
  const base = { id: newId(), type, x: 2, y: 2, rotationDeg: 0 }
  switch (type) {
    case 'text':
      return { ...base, width: 30, height: 6, dataSource: 'static', staticText: 'Matn', fontSize: 10, fontFamily: 'arial', fontWeight: 'normal', align: 'left' }
    case 'barcode':
      return { ...base, width: 40, height: 12, dataSource: 'backend', binding: 'serial', format: 'code128' }
    case 'qrcode':
    case 'datamatrix':
      return { ...base, width: 14, height: 14, dataSource: 'backend', binding: 'serial' }
    case 'image':
      return { ...base, width: 14, height: 14, src: '' }
    case 'line':
      return { ...base, width: 30, height: 1, orientation: 'horizontal', strokeWidth: 0.3 }
    default:
      return { ...base, width: 30, height: 15, strokeWidth: 0.3 }
  }
}

type Handle = 'nw' | 'n' | 'ne' | 'e' | 'se' | 's' | 'sw' | 'w'
const HANDLES: { h: Handle; style: React.CSSProperties; cursor: string }[] = [
  { h: 'nw', style: { left: -4, top: -4 }, cursor: 'nwse-resize' },
  { h: 'n', style: { left: 'calc(50% - 4px)', top: -4 }, cursor: 'ns-resize' },
  { h: 'ne', style: { right: -4, top: -4 }, cursor: 'nesw-resize' },
  { h: 'e', style: { right: -4, top: 'calc(50% - 4px)' }, cursor: 'ew-resize' },
  { h: 'se', style: { right: -4, bottom: -4 }, cursor: 'nwse-resize' },
  { h: 's', style: { left: 'calc(50% - 4px)', bottom: -4 }, cursor: 'ns-resize' },
  { h: 'sw', style: { left: -4, bottom: -4 }, cursor: 'nesw-resize' },
  { h: 'w', style: { left: -4, top: 'calc(50% - 4px)' }, cursor: 'ew-resize' },
]

export default function LabelEditor() {
  const { id } = useParams()
  const isNew = id === 'new'
  const nav = useNavigate()
  const qc = useQueryClient()
  const { can } = useAuth()
  const manage = can('label-templates', 'manage')
  const [tpl, setTpl] = useState<LabelTemplate | null>(isNew ? emptyTemplate : null)
  const [sel, setSel] = useState<string | null>(null)
  const [zoom, setZoom] = useState(8) // piksel / mm
  const [tab, setTab] = useState<'design' | 'preview'>('design')
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState<string | null>(null)
  const [dirty, setDirty] = useState(false)
  const [previewUrl, setPreviewUrl] = useState<string | null>(null)
  const [previewErr, setPreviewErr] = useState<string | null>(null)
  const meta = useQuery({ queryKey: ['label-bindings'], queryFn: () => get<BindingsResp>('/label-templates/bindings') })

  useEffect(() => {
    if (isNew) return
    get<LabelTemplate>(`/label-templates/${id}`)
      .then((t) => setTpl({ ...t, definition: { version: 1, elements: t.definition?.elements ?? [] } }))
      .catch((e) => setError(e.message))
  }, [id, isNew])

  useEffect(() => {
    if (!dirty) return
    const h = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', h)
    return () => window.removeEventListener('beforeunload', h)
  }, [dirty])

  const update = useCallback((fn: (t: LabelTemplate) => LabelTemplate) => {
    setTpl((t) => (t ? fn(t) : t))
    setDirty(true)
    setSaved(null)
  }, [])
  const patchEl = useCallback(
    (elId: string, patch: Partial<LabelElement>) =>
      update((t) => ({ ...t, definition: { ...t.definition, elements: t.definition.elements.map((e) => (e.id === elId ? { ...e, ...patch } : e)) } })),
    [update],
  )

  // ---- sichqoncha bilan surish / o'lchamini o'zgartirish ----
  const drag = useRef<{ id: string; mode: 'move' | Handle; sx: number; sy: number; orig: LabelElement } | null>(null)
  const onDown = (e: RPointerEvent, el: LabelElement, mode: 'move' | Handle) => {
    if (!manage) return
    e.stopPropagation()
    ;(e.target as HTMLElement).setPointerCapture(e.pointerId)
    setSel(el.id)
    drag.current = { id: el.id, mode, sx: e.clientX, sy: e.clientY, orig: { ...el } }
  }
  const onMove = (e: RPointerEvent) => {
    const d = drag.current
    if (!d) return
    const dx = (e.clientX - d.sx) / zoom
    const dy = (e.clientY - d.sy) / zoom
    const o = d.orig
    let { x, y, width: w, height: h } = o
    if (d.mode === 'move') {
      x = o.x + dx
      y = o.y + dy
    } else {
      if (d.mode.includes('e')) w = o.width + dx
      if (d.mode.includes('s')) h = o.height + dy
      if (d.mode.includes('w')) {
        x = o.x + dx
        w = o.width - dx
      }
      if (d.mode.includes('n')) {
        y = o.y + dy
        h = o.height - dy
      }
      // burchak tutqichlari proporsiyani saqlaydi
      if (d.mode.length === 2 && o.width > 0 && o.height > 0) {
        const ratio = o.width / o.height
        h = w / ratio
        if (d.mode.includes('n')) y = o.y + o.height - h
      }
      w = Math.max(1, w)
      h = Math.max(0.5, h)
    }
    patchEl(d.id, { x: round1(snap(x)), y: round1(snap(y)), width: round1(snap(w)), height: round1(snap(h)) })
  }
  const onUp = () => {
    drag.current = null
  }

  // ---- klaviatura ----
  useEffect(() => {
    const h = (e: KeyboardEvent) => {
      if (!sel || !manage) return
      const tag = (e.target as HTMLElement).tagName
      if (tag === 'INPUT' || tag === 'SELECT' || tag === 'TEXTAREA') return
      const step = e.shiftKey ? 2 : 0.5
      const el = tpl?.definition.elements.find((x) => x.id === sel)
      if (!el) return
      if (e.key === 'Delete' || e.key === 'Backspace') {
        update((t) => ({ ...t, definition: { ...t.definition, elements: t.definition.elements.filter((x) => x.id !== sel) } }))
        setSel(null)
      } else if (e.key === 'ArrowLeft') patchEl(sel, { x: round1(el.x - step) })
      else if (e.key === 'ArrowRight') patchEl(sel, { x: round1(el.x + step) })
      else if (e.key === 'ArrowUp') patchEl(sel, { y: round1(el.y - step) })
      else if (e.key === 'ArrowDown') patchEl(sel, { y: round1(el.y + step) })
      else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'd') {
        const copy = { ...el, id: newId(), x: el.x + 2, y: el.y + 2 }
        update((t) => ({ ...t, definition: { ...t.definition, elements: [...t.definition.elements, copy] } }))
        setSel(copy.id)
      } else return
      e.preventDefault()
    }
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [sel, tpl, manage, update, patchEl])

  // ---- server preview ----
  const loadPreview = useCallback(async () => {
    if (!tpl) return
    setPreviewErr(null)
    try {
      const blob = await postBlob('/label-templates/preview', tpl)
      setPreviewUrl((old) => {
        if (old) URL.revokeObjectURL(old)
        return URL.createObjectURL(blob)
      })
    } catch (e: any) {
      setPreviewErr(e.message)
    }
  }, [tpl])
  useEffect(() => {
    if (tab === 'preview') loadPreview()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab])

  const save = async () => {
    if (!tpl) return
    setError(null)
    try {
      if (isNew) {
        const r = await post<{ id: number }>('/label-templates', tpl)
        setDirty(false)
        qc.invalidateQueries({ queryKey: ['label-templates'] })
        nav(`/label-templates/${r.id}`, { replace: true })
      } else {
        const r = await put<{ version: number }>(`/label-templates/${id}`, tpl)
        setDirty(false)
        setTpl({ ...tpl, version: r.version })
        setSaved(`Saqlandi (v${r.version})`)
        qc.invalidateQueries({ queryKey: ['label-templates'] })
      }
    } catch (e: any) {
      setError(e.message)
    }
  }

  if (!tpl) return error ? <ErrorMsg error={error} /> : <Loading />
  const selected = tpl.definition.elements.find((e) => e.id === sel) ?? null
  const W = tpl.width_mm * zoom
  const H = tpl.height_mm * zoom

  return (
    <div>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Button variant="ghost" onClick={() => (!dirty || confirm("Saqlanmagan o'zgarishlar yo'qoladi. Chiqasizmi?")) && nav('/label-templates')}>
            ← Shablonlar
          </Button>
          <h1 className="text-xl font-semibold">{tpl.name || 'Yangi shablon'}</h1>
          {tpl.version && <span className="text-sm text-slate-500">v{tpl.version}</span>}
          {dirty && <span className="text-sm text-amber-600">saqlanmagan</span>}
          {saved && <span className="text-sm text-green-600">{saved}</span>}
        </div>
        <div className="flex items-center gap-2">
          <div className="flex overflow-hidden rounded-md border border-slate-300 text-sm dark:border-slate-600">
            {(['design', 'preview'] as const).map((t) => (
              <button key={t} onClick={() => setTab(t)} className={'px-3 py-1.5 ' + (tab === t ? 'bg-blue-600 text-white' : 'hover:bg-slate-100 dark:hover:bg-slate-800')}>
                {t === 'design' ? 'Dizayn' : 'Server preview'}
              </button>
            ))}
          </div>
          <label className="flex items-center gap-1 text-sm">
            Masshtab
            <input type="range" min={4} max={14} value={zoom} onChange={(e) => setZoom(Number(e.target.value))} />
          </label>
          {manage && <Button onClick={save}>Saqlash</Button>}
        </div>
      </div>
      <ErrorMsg error={error} />

      <div className="mt-3 grid grid-cols-[170px_1fr_300px] gap-4">
        {/* palitra */}
        <Card className="h-fit p-3">
          <div className="mb-2 text-xs font-semibold uppercase text-slate-400">Elementlar</div>
          <div className="space-y-1">
            {PALETTE.map((p) => (
              <Button
                key={p.type}
                variant="secondary"
                className="w-full !justify-start"
                disabled={!manage}
                onClick={() => {
                  const el = defaults(p.type)
                  update((t) => ({ ...t, definition: { ...t.definition, elements: [...t.definition.elements, el] } }))
                  setSel(el.id)
                  setTab('design')
                }}
              >
                + {p.label}
              </Button>
            ))}
          </div>
          <div className="mt-4 text-xs text-slate-500">
            Sudrab joylashtiring, tutqichlar bilan o'lchamini o'zgartiring. Strelkalar — 0,5 mm (Shift — 2 mm), Delete — o'chirish, Ctrl+D — nusxa.
          </div>
        </Card>

        {/* kanvas */}
        <div className="overflow-auto rounded-lg border border-slate-200 bg-slate-100 p-6 dark:border-slate-800 dark:bg-slate-900">
          {tab === 'design' ? (
            <div
              className="relative mx-auto bg-white shadow"
              style={{ width: W, height: H, color: '#000' }}
              onPointerMove={onMove}
              onPointerUp={onUp}
              onPointerDown={() => setSel(null)}
            >
              {[...tpl.definition.elements]
                .sort((a, b) => (a.zIndex ?? 0) - (b.zIndex ?? 0))
                .map((el) => (
                  <ElementView key={el.id} el={el} zoom={zoom} selected={el.id === sel} editable={manage} onDown={onDown} />
                ))}
            </div>
          ) : (
            <div className="text-center">
              {previewErr && <ErrorMsg error={previewErr} />}
              {previewUrl && <img src={previewUrl} alt="preview" className="mx-auto border border-slate-300 bg-white shadow" style={{ width: W }} />}
              <div className="mt-3 flex justify-center gap-2">
                <Button variant="secondary" onClick={loadPreview}>
                  Yangilash
                </Button>
              </div>
              <div className="mt-2 text-xs text-slate-500">Bu — serverning haqiqiy chop etish renderi (namuna ma'lumotlar bilan).</div>
            </div>
          )}
        </div>

        {/* xossalar */}
        <Card className="h-fit p-3">
          {selected ? (
            <ElementProps el={selected} meta={meta.data} manage={manage} onChange={(p) => patchEl(selected.id, p)} onRemove={() => { update((t) => ({ ...t, definition: { ...t.definition, elements: t.definition.elements.filter((x) => x.id !== selected.id) } })); setSel(null) }} />
          ) : (
            <TemplateProps tpl={tpl} manage={manage} onChange={(p) => update((t) => ({ ...t, ...p }))} />
          )}
        </Card>
      </div>
    </div>
  )
}

function ElementView({ el, zoom, selected, editable, onDown }: { el: LabelElement; zoom: number; selected: boolean; editable: boolean; onDown: (e: RPointerEvent, el: LabelElement, m: 'move' | Handle) => void }) {
  const style: React.CSSProperties = {
    position: 'absolute',
    left: el.x * zoom,
    top: el.y * zoom,
    width: el.width * zoom,
    height: el.height * zoom,
    transform: el.rotationDeg ? `rotate(${el.rotationDeg}deg)` : undefined,
    zIndex: (el.zIndex ?? 0) + (el.type === 'text' || el.type === 'barcode' ? 100 : 0),
    cursor: editable ? 'move' : 'default',
    outline: selected ? '1.5px solid #2563eb' : '1px dashed #cbd5e1',
    overflow: 'hidden',
    userSelect: 'none',
    touchAction: 'none',
  }
  const text = el.dataSource === 'backend' && el.binding ? `${el.prefix ?? ''}{${el.binding}}` : el.staticText ?? ''
  let content: React.ReactNode = null
  switch (el.type) {
    case 'text':
      content = (
        <div style={{ fontSize: Math.max(6, (el.fontSize ?? 10) * 0.3528 * zoom), fontWeight: el.fontWeight === 'bold' ? 700 : 400, textAlign: (el.align as any) || 'left', lineHeight: 1.1, whiteSpace: 'nowrap', fontFamily: el.fontFamily === 'consola' ? 'Consolas, monospace' : 'Arial, sans-serif' }}>
          {text}
        </div>
      )
      break
    case 'line':
      content = <div style={{ background: '#000', position: 'absolute', ...(el.orientation === 'vertical' ? { left: '50%', top: 0, bottom: 0, width: Math.max(1, (el.strokeWidth ?? 0.3) * zoom) } : { top: '50%', left: 0, right: 0, height: Math.max(1, (el.strokeWidth ?? 0.3) * zoom) }) }} />
      break
    case 'rect':
      content = <div style={{ position: 'absolute', inset: 0, border: `${Math.max(1, (el.strokeWidth ?? 0.3) * zoom)}px solid #000`, background: el.fillColor || 'transparent' }} />
      break
    case 'image':
      content = el.src ? <img src={el.src} alt="" draggable={false} style={{ width: '100%', height: '100%', objectFit: 'fill' }} /> : <div className="flex h-full items-center justify-center bg-slate-100 text-[10px] text-slate-500">Rasm</div>
      break
    default:
      content = (
        <div className="flex h-full flex-col items-center justify-center bg-slate-50 text-[10px] text-slate-600" style={{ backgroundImage: 'repeating-linear-gradient(45deg,#e2e8f0 0 3px,transparent 3px 6px)' }}>
          <b>{TYPE_LABEL[el.type]}</b>
          <span className="max-w-full truncate">{text}</span>
        </div>
      )
  }
  return (
    <div style={style} onPointerDown={(e) => onDown(e, el, 'move')}>
      {content}
      {selected && editable &&
        HANDLES.map((h) => (
          <div
            key={h.h}
            onPointerDown={(e) => onDown(e, el, h.h)}
            style={{ position: 'absolute', width: 8, height: 8, background: '#fff', border: '1.5px solid #2563eb', cursor: h.cursor, ...h.style }}
          />
        ))}
    </div>
  )
}

function Num({ label, value, onChange, step = 0.5, min }: { label: string; value: number | undefined; onChange: (v: number) => void; step?: number; min?: number }) {
  return (
    <Field label={label}>
      <Input type="number" step={step} min={min} value={value ?? 0} onChange={(e) => onChange(Number(e.target.value))} />
    </Field>
  )
}

function TemplateProps({ tpl, manage, onChange }: { tpl: LabelTemplate; manage: boolean; onChange: (p: Partial<LabelTemplate>) => void }) {
  return (
    <fieldset disabled={!manage} className="space-y-3">
      <div className="text-sm font-semibold">Shablon sozlamalari</div>
      <Field label="Nomi">
        <Input value={tpl.name} onChange={(e) => onChange({ name: e.target.value })} />
      </Field>
      <div className="grid grid-cols-2 gap-2">
        <Num label="Kenglik (mm)" value={tpl.width_mm} min={5} onChange={(v) => onChange({ width_mm: v })} />
        <Num label="Balandlik (mm)" value={tpl.height_mm} min={5} onChange={(v) => onChange({ height_mm: v })} />
        <Field label="DPI">
          <Select value={tpl.dpi} onChange={(e) => onChange({ dpi: Number(e.target.value) })}>
            <option value={203}>203</option>
            <option value={300}>300</option>
            <option value={600}>600</option>
          </Select>
        </Field>
        <Field label="Burish">
          <Select value={tpl.rotation_deg} onChange={(e) => onChange({ rotation_deg: Number(e.target.value) })}>
            <option value={0}>0°</option>
            <option value={90}>90°</option>
          </Select>
        </Field>
        <Num label="Density (0–15)" value={tpl.density} step={1} min={0} onChange={(v) => onChange({ density: v })} />
        <Num label="Tezlik" value={tpl.speed} step={1} min={0} onChange={(v) => onChange({ speed: v })} />
        <Num label="Gap (mm)" value={tpl.gap_mm} onChange={(v) => onChange({ gap_mm: v })} />
      </div>
      <Checkbox label="Printer sozlamasini ishlatish" checked={tpl.use_printer_defaults} onChange={(v) => onChange({ use_printer_defaults: v })} />
      <Checkbox label="Faqat o'lcham yuborish" checked={tpl.size_only} onChange={(v) => onChange({ size_only: v })} />
      <div className="text-xs text-slate-500">Element tanlansa, uning xossalari shu yerda chiqadi. O'zgartirish keyingi labellarga ta'sir qiladi (yangi versiya).</div>
    </fieldset>
  )
}

function ElementProps({ el, meta, manage, onChange, onRemove }: { el: LabelElement; meta?: BindingsResp; manage: boolean; onChange: (p: Partial<LabelElement>) => void; onRemove: () => void }) {
  const [upErr, setUpErr] = useState<string | null>(null)
  const isCode = el.type === 'barcode' || el.type === 'qrcode' || el.type === 'datamatrix'
  const hasValue = el.type === 'text' || isCode
  const groups = [...new Set(meta?.bindings.map((b) => b.group))]
  return (
    <fieldset disabled={!manage} className="space-y-3">
      <div className="flex items-center justify-between">
        <div className="text-sm font-semibold">{TYPE_LABEL[el.type]}</div>
        <Button type="button" variant="ghost" onClick={onRemove}>
          O'chirish
        </Button>
      </div>
      <div className="grid grid-cols-2 gap-2">
        <Num label="X (mm)" value={el.x} onChange={(v) => onChange({ x: v })} />
        <Num label="Y (mm)" value={el.y} onChange={(v) => onChange({ y: v })} />
        <Num label="Kenglik" value={el.width} min={0.5} onChange={(v) => onChange({ width: v })} />
        <Num label="Balandlik" value={el.height} min={0.5} onChange={(v) => onChange({ height: v })} />
        <Field label="Aylantirish">
          <Select value={el.rotationDeg ?? 0} onChange={(e) => onChange({ rotationDeg: Number(e.target.value) })}>
            {[0, 90, 180, 270].map((d) => (
              <option key={d} value={d}>
                {d}°
              </option>
            ))}
          </Select>
        </Field>
        <Num label="Z-tartib" value={el.zIndex} step={1} onChange={(v) => onChange({ zIndex: v })} />
      </div>

      {hasValue && (
        <>
          <Field label="Ma'lumot manbai">
            <Select value={el.dataSource ?? 'static'} onChange={(e) => onChange({ dataSource: e.target.value as any })}>
              <option value="static">Statik (qo'lda matn)</option>
              <option value="backend">Server o'zgaruvchisi</option>
            </Select>
          </Field>
          {(el.dataSource ?? 'static') === 'backend' ? (
            <>
              <Field label="O'zgaruvchi">
                <Select value={el.binding ?? ''} onChange={(e) => onChange({ binding: e.target.value })}>
                  <option value="">— tanlang —</option>
                  {groups.map((g) => (
                    <optgroup key={g} label={g}>
                      {meta?.bindings.filter((b) => b.group === g).map((b) => (
                        <option key={b.key} value={b.key}>
                          {b.label}
                        </option>
                      ))}
                    </optgroup>
                  ))}
                </Select>
              </Field>
              <Field label="Prefiks matn">
                <Input value={el.prefix ?? ''} onChange={(e) => onChange({ prefix: e.target.value })} />
              </Field>
              {el.binding === 'today' && (
                <Field label="Sana formati">
                  <Select value={el.dateFormat ?? 'DD.MM.YYYY'} onChange={(e) => onChange({ dateFormat: e.target.value })}>
                    {meta?.date_formats.map((f) => (
                      <option key={f}>{f}</option>
                    ))}
                  </Select>
                </Field>
              )}
            </>
          ) : (
            <Field label="Matn / qiymat">
              <Input value={el.staticText ?? ''} onChange={(e) => onChange({ staticText: e.target.value })} />
            </Field>
          )}
        </>
      )}

      {el.type === 'text' && (
        <div className="grid grid-cols-2 gap-2">
          <Num label="Shrift (pt)" value={el.fontSize} step={1} min={4} onChange={(v) => onChange({ fontSize: v })} />
          <Field label="Shrift">
            <Select value={el.fontFamily ?? 'arial'} onChange={(e) => onChange({ fontFamily: e.target.value })}>
              {meta?.fonts.map((f) => (
                <option key={f}>{f}</option>
              ))}
            </Select>
          </Field>
          <Field label="Qalinlik">
            <Select value={el.fontWeight ?? 'normal'} onChange={(e) => onChange({ fontWeight: e.target.value })}>
              <option value="normal">Oddiy</option>
              <option value="bold">Qalin</option>
            </Select>
          </Field>
          <Field label="Tekislash">
            <Select value={el.align ?? 'left'} onChange={(e) => onChange({ align: e.target.value })}>
              <option value="left">Chap</option>
              <option value="center">Markaz</option>
              <option value="right">O'ng</option>
            </Select>
          </Field>
        </div>
      )}
      {el.type === 'barcode' && (
        <Field label="Shtrix-kod turi">
          <Select value={el.format ?? 'code128'} onChange={(e) => onChange({ format: e.target.value })}>
            <option value="code128">Code128</option>
            <option value="ean13">EAN-13</option>
          </Select>
        </Field>
      )}
      {el.type === 'line' && (
        <div className="grid grid-cols-2 gap-2">
          <Field label="Yo'nalish">
            <Select value={el.orientation ?? 'horizontal'} onChange={(e) => onChange({ orientation: e.target.value })}>
              <option value="horizontal">Gorizontal</option>
              <option value="vertical">Vertikal</option>
            </Select>
          </Field>
          <Num label="Qalinlik (mm)" value={el.strokeWidth} step={0.1} onChange={(v) => onChange({ strokeWidth: v })} />
        </div>
      )}
      {el.type === 'rect' && (
        <div className="grid grid-cols-2 gap-2">
          <Num label="Chiziq (mm)" value={el.strokeWidth} step={0.1} onChange={(v) => onChange({ strokeWidth: v })} />
          <Field label="To'ldirish (#rrggbb)">
            <Input value={el.fillColor ?? ''} placeholder="bo'sh" onChange={(e) => onChange({ fillColor: e.target.value })} />
          </Field>
        </div>
      )}
      {el.type === 'image' && (
        <div className="space-y-2">
          <input
            type="file"
            accept="image/png,image/jpeg"
            className="text-xs"
            onChange={async (e) => {
              const f = e.target.files?.[0]
              if (!f) return
              setUpErr(null)
              try {
                const r = await upload<{ src: string }>('/label-templates/images', f)
                onChange({ src: r.src })
              } catch (err: any) {
                setUpErr(err.message)
              }
            }}
          />
          <ErrorMsg error={upErr} />
          <div className="text-xs text-slate-500">PNG yoki JPEG, 3 MB gacha. Chop etishda qora-oq qilinadi.</div>
        </div>
      )}
    </fieldset>
  )
}
