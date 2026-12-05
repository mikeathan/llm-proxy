import { onBeforeUnmount, onMounted, ref } from 'vue'
import { AdminApiService } from '../../services/admin/adminService'
import type { WeatherReading } from '../../types/admin'

// The service keeps a read for 30 minutes, so asking more often than this only reads its cache.
const REFRESH_MS = 10 * 60 * 1000

/** What the Weather card shows: the reading, and a failure to even ask (the server being unreachable), kept apart from "the weather is unavailable". Reads on mount and every ten minutes while on screen. */
export function useWeatherCard() {
  const reading = ref<WeatherReading | null>(null)
  const error = ref('')
  let timer: ReturnType<typeof setInterval> | undefined

  async function load() {
    try {
      reading.value = await AdminApiService.weather()
      error.value = ''
    } catch (e) {
      error.value = e instanceof Error ? e.message : 'The weather could not be asked for'
    }
  }

  onMounted(() => {
    void load()
    timer = setInterval(() => void load(), REFRESH_MS)
  })
  onBeforeUnmount(() => clearInterval(timer))

  return { reading, error, load }
}
