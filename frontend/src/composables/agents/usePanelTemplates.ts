import { ref } from 'vue'
import { PanelsService } from '../../services/agents/panelsService'
import { placeOnHome } from '../panels/usePanelDraftActions'
import { useToast } from '../useToast'
import { SOURCE_TEMPLATE_FAILED, sourceTemplateAdded } from '../../constants/panels'
import { errorMessage } from '../../utils/errors'
import type { PanelTemplate } from '../../types/panels'

/**
 * Adds the usual panel of a source (ADR-0113): the server made the panel from a read the source already has, so it is saved as it is (the
 * passphrase is asked by the shared client, like every panel change) and its card is put on Home. `busy` is the id of the template being added.
 */
export function usePanelTemplates() {
  const toast = useToast()
  const busy = ref('')

  async function add(template: PanelTemplate): Promise<boolean> {
    busy.value = template.id
    try {
      const saved = await PanelsService.add(template.panel)
      await placeOnHome(saved).catch(() => undefined)
      toast.success(sourceTemplateAdded(saved.title))
      return true
    } catch (err) {
      toast.error(errorMessage(err, SOURCE_TEMPLATE_FAILED))
      return false
    } finally {
      busy.value = ''
    }
  }

  return { busy, add }
}
