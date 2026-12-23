const TOKEN_KEY = 'mes_token'

const TV_KEY = 'mes_tv_key'

/** TV kaliti: /tv?key=... orqali bir marta beriladi, brauzerda saqlanadi va manzildan olib tashlanadi. */
export function tvKey(): string | null {
  try {
    if (location.pathname !== '/tv') return null
    const q = new URLSearchParams(location.search).get('key')
    if (q) {
      localStorage.setItem(TV_KEY, q)
      history.replaceState(null, '', '/tv')
      return q
    }
    return localStorage.getItem(TV_KEY)
  } catch {
    return null
  }
}

export const getToken = () => {
  const tv = tvKey()
  if (tv) return tv
  try {
    return localStorage.getItem(TOKEN_KEY)
  } catch {
    return null
  }
}
export const setToken = (t: string | null) => {
  try {
    if (t) localStorage.setItem(TOKEN_KEY, t)
    else localStorage.removeItem(TOKEN_KEY)
  } catch {
    /* ignore */
  }
}

export class ApiError extends Error {
  status: number
  data: any
  constructor(status: number, message: string, data: any) {
    super(message)
    this.status = status
    this.data = data
  }
}

let onUnauthorized: () => void = () => {}
export const setUnauthorizedHandler = (fn: () => void) => {
  onUnauthorized = fn
}

export async function api<T = any>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const token = getToken()
  if (token) headers['Authorization'] = 'Bearer ' + token
  let res: Response
  try {
    res = await fetch('/api' + path, { method, headers, body: body !== undefined ? JSON.stringify(body) : undefined })
  } catch {
    throw new ApiError(0, 'Serverga ulanib bo\'lmadi', null)
  }
  let data: any = null
  try {
    data = await res.json()
  } catch {
    /* bo'sh javob */
  }
  if (!res.ok) {
    if (res.status === 401 && token && path !== '/auth/login' && !tvKey()) onUnauthorized()
    throw new ApiError(res.status, data?.error || 'Xatolik yuz berdi (' + res.status + ')', data)
  }
  return data as T
}

export const get = <T = any,>(p: string) => api<T>('GET', p)
export const post = <T = any,>(p: string, b?: unknown) => api<T>('POST', p, b ?? {})
export const put = <T = any,>(p: string, b: unknown) => api<T>('PUT', p, b)
export const del = <T = any,>(p: string) => api<T>('DELETE', p)

// ---- turlar ----
export type Level = 'view' | 'manage'
export interface Perm {
  key: string
  level: Level
}
export interface Me {
  id: number
  login: string
  display_name: string
  is_superadmin: boolean
  permissions: Perm[]
}
export interface PermDef {
  key: string
  kind: 'route' | 'action'
  group: string
  label: string
}
export interface Line {
  id: number
  code: string
  name: string
  is_active: boolean
  is_archived: boolean
  sort_order: number
  note: string
  min_downtime_seconds: number
}
export interface Product {
  id: number
  name: string
  prefix: string
  index1: string
  index2: string
  comment: string
  deleted_at: string | null
  has_labels: boolean
}
export interface ShiftDef {
  shift_no: number
  name: string
  start: string
  end: string
}
export interface Schedule {
  effective_from: string
  status: 'past' | 'current' | 'upcoming'
  shifts: ShiftDef[]
}
export interface Reason {
  id: number
  category_id: number
  name: string
  kind: 'planned' | 'unplanned'
  comment_required: boolean
  requires_fault: boolean
  is_system: boolean
  is_active: boolean
  sort_order: number
}
export interface Category {
  id: number
  name: string
  sort_order: number
  reasons: Reason[]
}
export interface User {
  id: number
  login: string
  first_name: string
  last_name: string
  phone: string
  display_name: string
  is_active: boolean
  is_superadmin: boolean
  last_login_at: string | null
  permissions: Perm[]
  line_ids: number[]
}

export interface FaceQuality {
  detected: boolean
  pass: boolean
  reasons: string[]
  faces: number
  score: number
  blur: number
  brightness: number
  face_ratio: number
  yaw: number
  pitch: number
  roll: number
}
export interface UserFace {
  id: number
  created_at: string
  quality: FaceQuality
}

export async function download(path: string, filename: string) {
  const token = getToken()
  const res = await fetch('/api' + path, { headers: token ? { Authorization: 'Bearer ' + token } : {} })
  if (!res.ok) {
    let msg = 'Yuklab bo\'lmadi'
    try {
      msg = (await res.json()).error || msg
    } catch {
      /* ignore */
    }
    throw new ApiError(res.status, msg, null)
  }
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}

export async function upload<T = any>(path: string, file: File): Promise<T> {
  const fd = new FormData()
  fd.append('file', file)
  const token = getToken()
  let res: Response
  try {
    res = await fetch('/api' + path, { method: 'POST', headers: token ? { Authorization: 'Bearer ' + token } : {}, body: fd })
  } catch {
    throw new ApiError(0, "Serverga ulanib bo'lmadi", null)
  }
  let data: any = null
  try {
    data = await res.json()
  } catch {
    /* ignore */
  }
  if (!res.ok) throw new ApiError(res.status, data?.error || 'Xatolik yuz berdi (' + res.status + ')', data)
  return data as T
}

export interface PlanDay {
  date: string
  status: 'draft' | 'locked'
  past: boolean
  editable: boolean
  shifts: { shift_no: number; name: string }[]
}
export interface PlanProduct {
  id: number
  prefix: string
  name: string
  allow_overplan: boolean
}
export interface PlanItem {
  id: number
  date: string
  shift_no: number
  product_id: number
  planned_qty: number
  fact: number
  version: number
  allow_overplan: boolean
}
export interface PlanMonth {
  line_id: number
  month: string
  days: PlanDay[]
  products: PlanProduct[]
  items: PlanItem[]
}

export interface LabelElement {
  id: string
  type: 'text' | 'barcode' | 'qrcode' | 'datamatrix' | 'image' | 'line' | 'rect'
  x: number
  y: number
  width: number
  height: number
  dataSource?: 'static' | 'backend'
  binding?: string
  staticText?: string
  prefix?: string
  fontSize?: number
  fontFamily?: string
  fontWeight?: string
  align?: string
  dateFormat?: string
  format?: string
  src?: string
  strokeWidth?: number
  orientation?: string
  fillColor?: string
  zIndex?: number
  rotationDeg?: number
}
export interface LabelTemplate {
  id?: number
  name: string
  width_mm: number
  height_mm: number
  dpi: number
  rotation_deg: number
  density: number
  speed: number
  gap_mm: number
  use_printer_defaults: boolean
  size_only: boolean
  version?: number
  bindings?: number
  definition: { version: number; elements: LabelElement[] }
}
export interface PrinterBinding {
  id: number
  line_id: number
  line_code: string
  line_name: string
  printer_name: string
  label_template_id: number
  label_template_name: string
  print_language: 'tspl' | 'zpl'
  found: boolean
}

export async function postBlob(path: string, body: unknown): Promise<Blob> {
  const token = getToken()
  const res = await fetch('/api' + path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: 'Bearer ' + token } : {}) },
    body: JSON.stringify(body),
  })
  if (!res.ok) {
    let msg = 'Xatolik yuz berdi'
    try {
      msg = (await res.json()).error || msg
    } catch {
      /* ignore */
    }
    throw new ApiError(res.status, msg, null)
  }
  return res.blob()
}
