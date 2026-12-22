import { reactive } from 'vue'
import type { MoeColor } from '@moetopia/ui'

export interface ToastItem {
  id: number
  title: string
  description?: string
  color: MoeColor
  open: boolean
}

let nextId = 1
const toasts = reactive<ToastItem[]>([])

function push(title: string, color: MoeColor, description?: string) {
  const id = nextId++
  toasts.push({ id, title, description, color, open: true })
  if (toasts.length > 5) {
    toasts.splice(0, toasts.length - 5)
  }
}

function dismiss(id: number) {
  const index = toasts.findIndex((item) => item.id === id)
  if (index !== -1) {
    toasts.splice(index, 1)
  }
}

export function useToast() {
  return {
    toasts,
    dismiss,
    success: (title: string, description?: string) => push(title, 'success', description),
    error: (title: string, description?: string) => push(title, 'danger', description),
    warning: (title: string, description?: string) => push(title, 'warning', description),
    info: (title: string, description?: string) => push(title, 'info', description),
  }
}
