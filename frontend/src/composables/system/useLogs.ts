import { ref, onActivated, onDeactivated, onMounted, onUnmounted } from 'vue'
import { MetricsApiService } from '../../services/monitoring/metricsService'
import { POLL_INTERVAL_MS } from '../../constants/api'

const processLogLines = ref<string>('')
const processLogRunning = ref(false)
const processLogName = ref('')
const processLogReady = ref(false)
const processLogError = ref('')
const processLogsActive = ref(false)

const appLogLines = ref<string>('')
const appLogsFetched = ref(false)
const appLogsActive = ref(false)

// Byte offset the app log was read up to; undefined asks the server for a fresh tail.
let appLogOffset: number | undefined
// The appended text is trimmed to its newest lines so a long-open tab does not grow without bound.
const APP_LOG_MAX_CHARS = 512 * 1024

function capLog(text: string): string {
  if (text.length <= APP_LOG_MAX_CHARS) return text
  const cut = text.indexOf('\n', text.length - APP_LOG_MAX_CHARS)
  return cut < 0 ? text.slice(-APP_LOG_MAX_CHARS) : text.slice(cut + 1)
}

const isFetching = ref(false) 

// Private internal state
let _wasRunning = false
let pollTimer: ReturnType<typeof setTimeout> | null = null
let subscriberCount = 0

/**
 * The core logic loop. 
 * Uses recursive setTimeout to prevent request overlapping.
 */
async function poll() {
  if (isFetching.value) return
  isFetching.value = true

  try {
    // 1. Process Logs (Lazy: only while the process log is on screen)
    if (processLogsActive.value) {
      const data = await MetricsApiService.fetchLogs()
      processLogRunning.value = data.running
      processLogName.value = data.name ?? ''
      processLogReady.value = data.ready ?? false
      processLogError.value = data.error ?? ''

      if (data.running && !_wasRunning) {
        processLogLines.value = '' // Reset on new start
      }
      _wasRunning = data.running

      if (data.logs !== undefined) {
        processLogLines.value = data.logs
      }
    }

    // 2. App Logs (Lazy)
    if (appLogsActive.value) {
      const appData = await MetricsApiService.fetchAppLogs(appLogOffset)
      if (appData.logs !== undefined) {
        // A server without an offset (or the "file does not exist" notice) replaces the text, as before.
        const replace = appData.reset !== false || appData.offset === undefined
        appLogLines.value = replace ? appData.logs : capLog(appLogLines.value + appData.logs)
        appLogOffset = appData.offset
        appLogsFetched.value = true
      }
    }
  } catch (err: any) {
    console.error('[useLogs] Poll error:', err.message)
  } finally {
    isFetching.value = false
    // Schedule next poll only if we still have subscribers
    if (subscriberCount > 0) {
      pollTimer = setTimeout(poll, POLL_INTERVAL_MS)
    }
  }
}

export function useLogs() {
  // A kept-alive consumer (Activity, plan D19) counts as listening only while
  // it is on screen, so logs are not polled for a page nobody is looking at.
  let subscribed = false

  function subscribe() {
    if (subscribed) return
    subscribed = true
    subscriberCount++
    // Start polling only if this is the first listener
    if (subscriberCount === 1 && !pollTimer) {
      poll()
    }
  }

  function unsubscribe() {
    if (!subscribed) return
    subscribed = false
    subscriberCount--
    // Stop polling if no components are listening
    if (subscriberCount <= 0 && pollTimer) {
      clearTimeout(pollTimer)
      pollTimer = null
    }
  }

  onMounted(subscribe)
  onActivated(subscribe)
  onDeactivated(unsubscribe)
  onUnmounted(unsubscribe)

  // Actions
  const clearProcessLogs = async () => {
    await MetricsApiService.clearLogs()
    processLogLines.value = ''
  }

  const clearAppLogs = async () => {
    await MetricsApiService.clearAppLogs()
    appLogLines.value = ''
    appLogOffset = undefined
  }

  return {
    // State
    processLogLines,
    processLogRunning,
    processLogName,
    processLogReady,
    processLogError,
    processLogsActive,
    appLogLines,
    appLogsFetched,
    appLogsActive,
    isFetching,
    // Actions
    clearProcessLogs,
    clearAppLogs,
    refresh: poll, // Manual trigger
  }
}