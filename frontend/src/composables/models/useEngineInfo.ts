import { readonly, ref } from "vue";
import { AdminApiService } from "../../services/admin/adminService";
import { errorMessage } from "../../utils/errors";
import type { EngineInfo } from "../../types/llama";

// What the configured llama-server is and takes, shared by the Engine tab and the model editor. The server remembers its answer until the
// program changes, so each page asks again when it opens.

const engine = ref<EngineInfo | null>(null);
let reading: Promise<void> | null = null;

async function read(): Promise<void> {
  try {
    engine.value = await AdminApiService.fetchEngine();
  } catch (e) {
    engine.value = { binary: "", version: "", options: [], error: errorMessage(e) };
  } finally {
    reading = null;
  }
}

/** Reads it once for everyone who asks at the same time. */
const refresh = (): Promise<void> => (reading ??= read());

export function useEngineInfo() {
  return { engine: readonly(engine) as typeof engine, refresh };
}
