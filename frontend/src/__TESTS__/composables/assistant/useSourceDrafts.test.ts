import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { parseSourceDraft, SOURCE_DRAFT_KIND, useSourceDrafts } from '../../../composables/assistant/useSourceDrafts'
import { memoryStorage } from '../../helpers/memoryStorage'

const draft = (about = 'Media server') => ({
  name: 'jellyfin', about, url: 'http://192.168.50.10:8096', host: '192.168.50.10:8096', auth_kind: 'header', auth_header: 'Authorization',
  reads: [{ name: 'counts', path: '/Items/Counts', fields: [{ label: 'Movies', path: 'MovieCount' }] }],
})

describe('useSourceDrafts', () => {
  it('shows one card per source in a conversation, and a redraft replaces it', () => {
    const { offer, visible, cards } = useSourceDrafts(ref('a'), memoryStorage())
    offer('a', { kind: SOURCE_DRAFT_KIND, workspace_id: 'ws', data: draft() })
    offer('a', { kind: SOURCE_DRAFT_KIND, workspace_id: 'ws', data: draft('Films') })
    offer('b', { kind: SOURCE_DRAFT_KIND, workspace_id: 'ws', data: draft() })
    expect(cards.value).toHaveLength(2)
    expect(visible.value.map((c) => c.source.about)).toEqual(['Films'])
  })

  it('takes only its own kind and only data shaped like a source', () => {
    const { offer, cards } = useSourceDrafts(ref('a'), memoryStorage())
    offer('a', { kind: 'panel_draft', workspace_id: 'ws', data: draft() })
    offer('a', { kind: SOURCE_DRAFT_KIND, workspace_id: 'ws', data: { ...draft(), auth_kind: 'magic' } })
    offer('a', { kind: SOURCE_DRAFT_KIND, workspace_id: 'ws', data: { ...draft(), reads: [{ name: 'x' }] } })
    expect(cards.value).toHaveLength(0)
  })

  it('takes a draft that signs in with a user and password', () => {
    expect(parseSourceDraft({ ...draft(), auth_kind: 'basic', auth_header: '' })).toMatchObject({ name: 'jellyfin', auth_kind: 'basic' })
  })

  it('never carries a key, even when the data names one', () => {
    expect(parseSourceDraft({ ...draft(), secret: 'k' })).not.toHaveProperty('secret')
  })
})
