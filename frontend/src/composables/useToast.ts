import { ref } from 'vue';
import type { ToastAction, ToastType } from '../types/ui';

interface Toast {
  id: string;
  message: string;
  type: ToastType;
  duration?: number;
  action?: ToastAction;
}

/** How long a notice with a button stays: long enough to read it and decide. */
export const ACTION_TOAST_MS = 10000;
/** How long a notice stays after the pointer or focus leaves it. */
const RESUME_MS = 4000;

const toasts = ref<Toast[]>([]);
const timers = new Map<string, ReturnType<typeof setTimeout>>();

const remove = (id: string) => {
  clearTimeout(timers.get(id));
  timers.delete(id);
  toasts.value = toasts.value.filter((t) => t.id !== id);
};

const arm = (id: string, ms: number) => {
  clearTimeout(timers.get(id));
  timers.set(id, setTimeout(() => remove(id), ms));
};

/** A notice stays while the pointer or keyboard focus is on it, so a button is never taken away under the finger. */
const pause = (id: string) => clearTimeout(timers.get(id));
const resume = (id: string) => {
  const t = toasts.value.find((x) => x.id === id);
  if (t && (t.duration ?? 0) > 0) arm(id, RESUME_MS);
};

export function useToast() {
  const show = (message: string, type: ToastType = 'info', duration = 3000, action?: ToastAction) => {
    const id = Math.random().toString(36).substring(2, 9);
    toasts.value.push({ id, message, type, duration, action });
    if (duration > 0) arm(id, duration);
  };

  const success = (msg: string) => show(msg, 'success');
  const error = (msg: string) => show(msg, 'error', 5000);
  const info = (msg: string) => show(msg, 'info');
  const warn = (msg: string) => show(msg, 'warning');
  /** A success notice with an Undo button that stays for ten seconds, and longer while the pointer or focus is on it. */
  const undoable = (msg: string, run: ToastAction['run'], label = 'Undo') => show(msg, 'success', ACTION_TOAST_MS, { label, run });

  return {
    toasts,
    show,
    success,
    error,
    info,
    warn,
    undoable,
    remove,
    pause,
    resume,
  };
}
