// Task display and edit rules shared by the task components, as window.TaskView. The server keeps
// only the keys (model_task.go); labels and colors live here.

export const statuses = [['todo', 'To do'], ['doing', 'In progress'], ['done', 'Done']]
export const priorities = [[3, 'High'], [2, 'Normal'], [1, 'Low']]
export const durations = [
  [15, '15min'], [30, '30min'], [60, '1h'], [120, '2h'], [180, '3h'],
  [240, '4h'], [300, '5h'], [360, '6h'], [420, '7h'], [480, '8h'],
]
export const defaultDuration = 30
export const durationButton = (active) => (active ? 'btn-primary' : 'btn') + ' px-2 py-1 text-xs'

export function durationMinutes(task) {
  return task.start_at != null && task.end_at != null ? (task.end_at - task.start_at) / 60 : null
}

// Store duration through the existing calendar endpoints, so dragging keeps it intact.
export function durationParams(start, minutes) {
  return {
    start_at: start == null ? null : new Date(start * 1000).toISOString(),
    end_at: start == null ? null : new Date((start + minutes * 60) * 1000).toISOString(),
  }
}

export const statusLabel = (sid) => statuses.find((s) => s[0] === sid)?.[1] || sid
export const priorityLabel = (id) => priorities.find((p) => p[0] === id)?.[1] || ''

// badge colors (PostWind classes) by status_sid and priority_id
export const statusTone = {
  todo: 'border-stone-300 bg-stone-100 text-stone-700',
  doing: 'border-amber-300 bg-amber-50 text-amber-800',
  done: 'border-emerald-300 bg-emerald-50 text-emerald-800',
}
export const priorityTone = {
  3: 'border-red-200 bg-red-50 text-red-700',
  2: 'border-stone-200 bg-white text-stone-600',
  1: 'border-stone-200 bg-white text-stone-400',
}

// chipTone is the colors (PostWind classes) of a task's chip on a calendar
export function chipTone(task) {
  if (task.status_sid === 'done') return 'bg-stone-100 text-stone-400 line-through hover:bg-stone-200'
  if (task.priority_id === 3) return 'bg-red-50 text-red-800 hover:bg-red-100'
  return 'bg-indigo-50 text-indigo-800 hover:bg-indigo-100'
}

// --- dialogs and saves ---

// true once the open dialog saved the task: the page under it reloads when the dialog closes
let changed = false

// filter is the user the page shows the tasks of (space-header sets it from the server's ?u=), ''
// for all
let filter = ''

export function setFilter(ref) {
  filter = ref || ''
}

// add creates a task from params; on a page filtered to a user it is theirs, so it stays in view
export function add(params) {
  return Api('task/create', filter ? { ...params, user_refs: [filter] } : params)
}

// reload fetches the page again (fez pjax), e.g. after a list change
export function reload() {
  changed = false
  Fez.refresh()
}

// open shows the task in its dialog
export function open(ref) {
  Dialog.big(`/tasks/${ref}/dialog`, { onclose: () => changed && reload() })
}

// create asks for a new task in a small dialog (start: a datetime-local value to prefill), then
// opens it
export function create(spaceRef, start = '') {
  Dialog.center(Fez.tag('task-new', { space_ref: spaceRef, start }))
}

// saved takes the task a save answered with: the dialog's parts re-render from it (task:saved)
export function saved(task) {
  changed = true
  Fez.publish('task:saved', task)
  return task
}

// update saves params on the task; null when it failed (Api toasted why)
export function update(ref, params) {
  return Api('task/update', { ref, ...params }).then(saved, () => null)
}

// remove deletes the task and closes its dialog
export function remove(ref) {
  return Api('task/delete', { ref }).then(() => {
    changed = true
    Dialog.close()
  }, () => null)
}

// --- time ---
// The API speaks Unix seconds out and RFC 3339 in; forms use datetime-local in the browser's zone.

const pad = (n) => String(n).padStart(2, '0')
const DAY = new Intl.DateTimeFormat(undefined, { weekday: 'short', day: 'numeric', month: 'short' })
const TIME = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' })
const HOUR = new Intl.DateTimeFormat(undefined, { hour: 'numeric' })

// dayKey is a Date's local day, 2026-12-08
export const dayKey = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`

// toInput is a Unix time as a datetime-local value, '' for none
export function toInput(unix) {
  if (unix == null) return ''
  const d = new Date(unix * 1000)
  return `${dayKey(d)}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

// fromInput is a datetime-local value (local time) as RFC 3339, null when blank
export const fromInput = (value) => (value ? new Date(value).toISOString() : null)

// time is a Unix time's clock time, 09:30
export const time = (unix) => TIME.format(new Date(unix * 1000))

// date is a Unix time's day, "Tue, Dec 8"
export const date = (unix) => DAY.format(new Date(unix * 1000))

// hour is an hour of the day as a short label, "9 AM"
export const hour = (h) => HOUR.format(new Date(2000, 0, 1, h))

const dayTime = (unix) => `${date(unix)} ${time(unix)}`

// range is a task's time as text: "Tue, 8 Dec 10:00 - 12:00", "due Fri, 11 Dec 17:00", ''.
// withDay false leaves the day out of a one-day task ("10:00 - 12:00"), for a list of one day.
export function range(task, withDay = true) {
  const { start_at: start, end_at: end } = task
  if (start == null && end == null) return ''
  const sameDay = start == null || end == null || dayKey(new Date(start * 1000)) === dayKey(new Date(end * 1000))
  const at = withDay || !sameDay ? dayTime : time
  if (start == null) return 'due ' + at(end)
  if (end == null) return at(start)
  return `${at(start)} - ${sameDay ? time(end) : at(end)}`
}

// when is a task's place in time: its start, else its finish; null without either
export const when = (task) => task.start_at ?? task.end_at

// Move the task's dated endpoints together, preserving duration and missing endpoints.
export function rescheduleParams(task, unix) {
  const delta = unix - when(task)
  const params = {}
  for (const key of ['start_at', 'end_at']) {
    if (task[key] != null) params[key] = new Date((task[key] + delta) * 1000).toISOString()
  }
  return params
}

// day is the local midnight offset days from today, in Unix seconds: day(0) today, day(-1) yesterday
export function day(offset) {
  const d = new Date()
  d.setHours(0, 0, 0, 0)
  d.setDate(d.getDate() + offset)
  return d.getTime() / 1000
}

// bucket is the day a task falls on (its when): past, yesterday, today, tomorrow or future; null
// without a date
export function bucket(task) {
  const t = when(task)
  if (t == null) return null
  if (t < day(-1)) return 'past'
  if (t < day(0)) return 'yesterday'
  if (t < day(1)) return 'today'
  if (t < day(2)) return 'tomorrow'
  return 'future'
}
