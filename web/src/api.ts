import { ref } from 'vue'
export type Field = {
  key: string
  label: string
  type: string
  required?: boolean
  disabled?: boolean
  deleted?: boolean
  options?: string[]
  min?: number | null
  max?: number | null
}
export type Account = {
  id: number
  username: string
  nickname: string
  role: string
  disabled: boolean
  version: number
}
export type Outcome = {version:number;result:string;winningPrice:number|null;contractPrice:number|null;lossReason:string;updated:string;updatedBy:string;unlocksAt:string;canEdit:boolean;hint:string;postponedDate:string;data:Record<string,any>}
export type Entry = {
  owner: number
  outcome: Outcome
  id: number
  version: number
  formVersion: number
  name: string
  updated: string
  status: string
  reason: string
  data: Record<string, any>
}
export type Session = { user: Account; version: number; fields: Field[]; deadline: string }
export const roles: Record<string, string> = { reporter: '填报人', manager: '汇总员', admin: '管理员' }
export const statuses: Record<string, string> = {
  draft: '草稿',
  submitted: '已提交',
  returned: '已退回',
}
export const types: Record<string, string> = {
  text: '单行文本',
  textarea: '多行文本',
  number: '数字',
  date: '日期',
  location: '省市区地点',
  select: '单选',
  multiSelect: '多选',
  boolean: '是/否',
  attachment: '私有附件',
  serial: '自动序号',
}
export const token = ref(sessionStorage.getItem('tb-token') || '')
export const busy = ref(false),
  error = ref(''),
  success = ref('')
let timer: number
export function message(text: string) {
  success.value = text
  clearTimeout(timer)
  timer = window.setTimeout(() => (success.value = ''), 3200)
}
export function remember(value: string) {
  token.value = value
  if (value) sessionStorage.setItem('tb-token', value)
  else sessionStorage.removeItem('tb-token')
}
export async function task(fn: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  success.value = ''
  try {
    await fn()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '请求失败，请稍后重试'
  } finally {
    busy.value = false
  }
}
async function request(path: string, body?: unknown) {
  const headers: Record<string, string> = {}
  if (token.value) headers.Authorization = 'Bearer ' + token.value
  const form = body instanceof FormData
  if (body && !form) headers['Content-Type'] = 'application/json'
  const r = await fetch('/api/' + path, {
    headers,
    method: body ? 'POST' : 'GET',
    body: form ? body : body ? JSON.stringify(body) : undefined,
  })
  if (!r.ok) {
    if (r.status === 401) remember('')
    const problem = await r.json().catch(() => ({}))
    throw Error(problem.error || '请求失败 (' + r.status + ')')
  }
  return r
}
export async function api<T = any>(path: string, body?: unknown): Promise<T> {
  return (await request(path, body)).json()
}
export async function download(path: string) {
  const r = await request(path)
  const cd = r.headers.get('content-disposition') || ''
  const name = cd.match(/filename\*=utf-8''([^;]+)/i)?.[1]
  const a = document.createElement('a')
  a.download = name ? decodeURIComponent(name) : cd.match(/filename="?([^";]+)/)?.[1] || '附件'
  a.href = URL.createObjectURL(await r.blob())
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 5000)
}
export function bj(date: string) {
  if (!date) return ''
  return new Date(Date.parse(date) + 28800000).toISOString().slice(0, 19).replace('T', ' ')
}
export function display(f: Field, v: any) {
  if (v == null || v === '') return '—'
  if (f.key === 'category') return ['自投', '其它1', '其它2'][['a', 'b', 'c'].indexOf(v)]
  if (typeof v === 'boolean') return v ? '是' : '否'
  if (Array.isArray(v)) return v.join('、')
  return v
}
export function copy<T>(v: T): T {
  return JSON.parse(JSON.stringify(v))
}
