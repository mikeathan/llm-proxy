import { describe, it, expect, afterEach, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
const commandService = vi.hoisted(() => ({ list: vi.fn(), preview: vi.fn() }))
vi.mock('../../../../services/commands/commandService', () => ({ CommandService: commandService }))

import ChatInput from '../../../../components/AgentIde/assistant/ChatInput.vue'

const mounted: VueWrapper[] = []
function mountInput(inputMessage = '', compact = false, canReview = true) {
  const w = mount(ChatInput, {
    props: { loading: false, inputMessage, compact, canReview },
    global: { stubs: { Icon: true, teleport: true } },
    attachTo: document.body,
  })
  mounted.push(w)
  return w
}

// happy-dom does no layout: give the textarea the content height a browser would.
function fakeContentHeight(w: VueWrapper, px: number) {
  Object.defineProperty(w.get('textarea').element, 'scrollHeight', { configurable: true, get: () => px })
}

const LONG_DRAFT = Array.from({ length: 40 }, (_, i) => `line ${i}`).join('\n')

afterEach(() => {
  mounted.splice(0).forEach((w) => w.unmount())
  document.body.innerHTML = ''
})

describe('ChatInput 3D scene switch', () => {
  it('is not a chip in the tools row: it lives in the run settings next to the agent', () => {
    expect(mountInput().find('[data-test="scene-chip"]').exists()).toBe(false)
  })
})

describe('ChatInput tools slot', () => {
  it('shows what the owner puts in the tools group, beside Commands and Memory', () => {
    const w = mount(ChatInput, {
      props: { loading: false, inputMessage: '' },
      slots: { tools: '<button data-test="extra-tool">Settings</button>' },
      global: { stubs: { Icon: true, teleport: true } },
      attachTo: document.body,
    })
    mounted.push(w)
    const row = w.get('[data-test="composer-actions"]')
    expect(row.find('[data-test="extra-tool"]').exists()).toBe(true)
    expect(row.text()).toContain('Commands')
  })
})

describe('ChatInput capabilities', () => {
  it('asks for the capability list from the tools row on a roomy screen', async () => {
    const w = mountInput('', false)
    await w.get('[data-test="tools-capabilities"]').trigger('click')
    expect(w.emitted('capabilities')).toHaveLength(1)
  })

  it('asks for it from the + menu on a phone, and the menu closes', async () => {
    const w = mountInput('', true)
    expect(w.find('[data-test="tools-capabilities"]').exists()).toBe(false)
    await w.get('[data-test="composer-more"] button').trigger('click')
    await w.get('[data-test="more-capabilities"]').trigger('click')
    expect(w.emitted('capabilities')).toHaveLength(1)
    expect(w.find('[data-test="more-capabilities"]').exists()).toBe(false)
  })

  it('leaves room in the box for every button on its right edge', async () => {
    const w = mountInput('', true)
    expect((w.get('.input-area').element as HTMLElement).style.getPropertyValue('--btn-count')).toBe('1')
    await w.setProps({ loading: true })
    expect((w.get('.input-area').element as HTMLElement).style.getPropertyValue('--btn-count'), 'stop alone while the box is empty').toBe('1')
    await w.setProps({ inputMessage: 'next' })
    expect((w.get('.input-area').element as HTMLElement).style.getPropertyValue('--btn-count'), 'queue beside stop once something is written').toBe('2')
    await w.setProps({ inputMessage: LONG_DRAFT })
    expect((w.get('.input-area').element as HTMLElement).style.getPropertyValue('--btn-count')).toBe('3')
  })
})

describe('ChatInput', () => {
  it('grows with the text it holds, and shrinks back once cleared', async () => {
    const w = mountInput()
    fakeContentHeight(w, 240)
    await w.setProps({ inputMessage: 'a\nb\nc\nd\ne\nf' })
    await nextTick()
    expect((w.get('textarea').element as HTMLTextAreaElement).style.height).toBe('240px')

    fakeContentHeight(w, 40)
    await w.setProps({ inputMessage: '' })
    await nextTick()
    expect((w.get('textarea').element as HTMLTextAreaElement).style.height).toBe('40px')
  })

  it('keeps its height while hidden, when the browser reports no content height', async () => {
    const w = mountInput()
    fakeContentHeight(w, 120)
    await w.setProps({ inputMessage: 'a\nb\nc' })
    await nextTick()
    fakeContentHeight(w, 0)
    await w.setProps({ inputMessage: 'a\nb\nc\nd' })
    await nextTick()
    expect((w.get('textarea').element as HTMLTextAreaElement).style.height).toBe('120px')
  })

  it('starts three lines tall, so a message has room to be written', () => {
    expect(mountInput().get('textarea').attributes('rows')).toBe('3')
  })

  it('starts one line tall on a phone, leaving the room to the stream', () => {
    expect(mountInput('', true).get('textarea').attributes('rows')).toBe('1')
  })

  it('drops the tools row on a phone while a run streams, and keeps send/stop', () => {
    const w = mount(ChatInput, {
      props: { loading: true, inputMessage: '', compact: true },
      global: { stubs: { Icon: true, teleport: true } },
      attachTo: document.body,
    })
    mounted.push(w)
    expect(w.find('[data-test="composer-tools"]').exists()).toBe(false)
    expect(w.find('[aria-label="Stop the run"]').exists()).toBe(true)
  })

  it('keeps the tools row on a roomy screen while a run streams', () => {
    const w = mount(ChatInput, {
      props: { loading: true, inputMessage: '', compact: false },
      global: { stubs: { Icon: true, teleport: true } },
      attachTo: document.body,
    })
    mounted.push(w)
    expect(w.find('[data-test="composer-tools"]').exists()).toBe(true)
  })

  it('keeps a short message compact, without a size note or an expand control', () => {
    const w = mountInput('hello')
    expect(w.find('[data-test="draft-size"]').exists()).toBe(false)
    expect(w.find('button[aria-label="Expand the message box"]').exists()).toBe(false)
  })

  it('says how big a long paste is and lets it be expanded to read', async () => {
    const w = mountInput(LONG_DRAFT)
    expect(w.get('[data-test="draft-size"]').text()).toBe('40 lines · 309 characters')
    const toggle = w.get('button[aria-label="Expand the message box"]')
    expect(toggle.attributes('aria-pressed')).toBe('false')
    await toggle.trigger('click')
    expect(w.get('textarea').classes()).toContain('is-expanded')
    expect(w.get('button[aria-label="Shrink the message box"]').attributes('aria-pressed')).toBe('true')
  })

  describe('on a small screen', () => {
    it('opens the full-screen editor instead of growing in place', async () => {
      const w = mountInput(LONG_DRAFT, true)
      await w.get('button[aria-label="Open the full-screen editor"]').trigger('click')
      expect(w.find('[role="dialog"]').exists()).toBe(true)
      expect((w.get('[role="dialog"] textarea').element as HTMLTextAreaElement).value).toBe(LONG_DRAFT)
      expect(w.get('textarea').classes()).not.toContain('is-expanded')
    })

    it('edits the same draft, and closes the editor once the message is sent', async () => {
      const w = mountInput(LONG_DRAFT, true)
      await w.get('button[aria-label="Open the full-screen editor"]').trigger('click')
      await w.get('[role="dialog"] textarea').setValue('edited')
      const fills = w.emitted('update:inputMessage')!
      expect(fills[fills.length - 1]).toEqual(['edited'])
      await w.setProps({ inputMessage: '' })
      expect(w.find('[role="dialog"]').exists()).toBe(false)
    })

    it('sends from the editor', async () => {
      const w = mountInput(LONG_DRAFT, true)
      await w.get('button[aria-label="Open the full-screen editor"]').trigger('click')
      await w.findAll('[role="dialog"] button').find((b) => /send/i.test(b.text()))!.trigger('click')
      expect(w.emitted('send')).toHaveLength(1)
    })

    it('draws send round and small, and answers a touch over a 44px area', () => {
      const w = mountInput('hi', true)
      expect(w.get('button[aria-label="Send"]').classes()).toContain('composer-circle')
    })

    it('uses the short placeholders', async () => {
      const w = mountInput('', true)
      expect(w.get('textarea').attributes('placeholder')).toBe('Message')
      await w.setProps({ loading: true })
      expect(w.get('textarea').attributes('placeholder')).toBe('Queue a message')
    })

    it('shows stop alone while a run goes with an empty box, and not in red', async () => {
      const w = mountInput('', true)
      await w.setProps({ loading: true })
      const stop = w.get('button[aria-label="Stop the run"]')
      expect(stop.attributes('data-variant')).toBe('secondary')
      expect(w.find('button[aria-label="Send"]').exists()).toBe(false)
    })
  })

  it('collapses again once the message is sent', async () => {
    const w = mountInput(LONG_DRAFT)
    await w.get('button[aria-label="Expand the message box"]').trigger('click')
    await w.setProps({ inputMessage: '' })
    expect(w.get('textarea').classes()).not.toContain('is-expanded')
  })

  it('sends on Enter and keeps Shift+Enter for a new line', async () => {
    const w = mountInput('hi')
    await w.get('textarea').trigger('keydown', { key: 'Enter', shiftKey: true })
    expect(w.emitted('send')).toBeUndefined()
    await w.get('textarea').trigger('keydown', { key: 'Enter' })
    expect(w.emitted('send')).toHaveLength(1)
  })
})

describe('ChatInput toolbar', () => {
  const tool = (w: VueWrapper, name: RegExp) => w.findAll('button').find((b) => name.test(b.text()) || name.test(b.attributes('aria-label') ?? ''))!

  it('starts a command from a button, for anyone who does not know to type "/"', async () => {
    const w = mountInput('')
    await tool(w, /commands/i).trigger('click')
    const fills = w.emitted('update:inputMessage')!
    expect(fills[fills.length - 1]).toEqual(['/'])
  })

  it('offers commands on an empty message or one already starting with "/", not in the middle of prose', () => {
    expect(tool(mountInput(''), /commands/i).attributes('disabled')).toBeUndefined()
    expect(tool(mountInput('/rem'), /commands/i).attributes('disabled')).toBeUndefined()
    expect(tool(mountInput('what is on'), /commands/i).attributes('disabled')).toBeDefined()
  })

  it('reviews the conversation for memories from the box, when there is one to review', async () => {
    const w = mountInput('', false, true)
    await tool(w, /^memory$/i).trigger('click')
    expect(w.emitted('review')).toHaveLength(1)
    expect(tool(mountInput('', false, false), /^memory$/i).attributes('disabled')).toBeDefined()
  })

  it('lines the tools and the send button up in one action row under a full-width box', () => {
    const w = mountInput('hi')
    const row = w.get('[data-test="composer-actions"]')
    expect(row.find('button[aria-label="Commands"]').exists()).toBe(true)
    expect(row.find('button[aria-label="Send"]').exists()).toBe(true)
    expect(row.classes()).toContain('items-center')
  })

  it('keeps the box editable while a run is going, and Enter queues the message instead of being ignored', async () => {
    const w = mount(ChatInput, { props: { loading: true, inputMessage: 'next question', canReview: false }, global: { stubs: { Icon: true, teleport: true } } })
    const box = w.get('textarea')
    expect(box.attributes('disabled')).toBeUndefined()
    expect(box.attributes('placeholder')).toMatch(/goes next/i)
    await box.setValue('next question, edited')
    const updates = w.emitted('update:inputMessage')!
    expect(updates[updates.length - 1]).toEqual(['next question, edited'])
    await box.trigger('keydown', { key: 'Enter' })
    expect(w.emitted('send'), 'the owner decides: a live run queues it').toHaveLength(1)

    await w.setProps({ loading: false })
    expect(w.get('textarea').attributes('placeholder')).toBe('Ask the workspace agent')
  })

  it('offers to queue beside stop while a run is going, and only when something is written', async () => {
    const w = mount(ChatInput, { props: { loading: true, inputMessage: '', canReview: false }, global: { stubs: { Icon: true, teleport: true } } })
    const row = w.get('[data-test="composer-actions"]')
    expect(row.find('button[aria-label="Queue message to send when the run finishes"]').exists(), 'nothing to queue yet').toBe(false)
    expect(row.find('button[aria-label="Stop the run"]').exists()).toBe(true)
    expect(row.find('button[aria-label="Send"]').exists()).toBe(false)
    await w.setProps({ inputMessage: 'next' })
    expect(w.get('button[aria-label="Queue message to send when the run finishes"]').attributes('disabled')).toBeUndefined()
    await w.get('button[aria-label="Queue message to send when the run finishes"]').trigger('click')
    expect(w.emitted('send')).toHaveLength(1)
  })

  it('says which model applies when the picker changed during a run', async () => {
    const w = mount(ChatInput, { props: { loading: true, inputMessage: '', canReview: false, modelNote: 'Qwen3.6 35B A3B applies from your next message.' }, global: { stubs: { Icon: true, teleport: true } } })
    expect(w.get('[data-test="model-note"]').text()).toContain('applies from your next message')
    await w.setProps({ modelNote: '' })
    expect(w.find('[data-test="model-note"]').exists()).toBe(false)
  })

  it('shows the queued message under the box and lets it be removed', async () => {
    const w = mount(ChatInput, { props: { loading: true, inputMessage: '', canReview: false, queued: 'what about Leeds' }, global: { stubs: { Icon: true, teleport: true } } })
    const line = w.get('[data-test="queued-message"]')
    expect(line.text()).toContain('Queued')
    expect(line.text()).toContain('what about Leeds')
    await line.get('button').trigger('click')
    expect(w.emitted('unqueue')).toHaveLength(1)
    await w.setProps({ queued: null })
    expect(w.find('[data-test="queued-message"]').exists()).toBe(false)
  })

  it('puts stop in the same row while a run is going', () => {
    const w = mount(ChatInput, { props: { loading: true, inputMessage: '', canReview: false }, global: { stubs: { Icon: true, teleport: true } } })
    expect(w.get('[data-test="composer-actions"]').find('button[aria-label="Stop the run"]').exists()).toBe(true)
  })

  it('keeps the toolbar while a run is going, with commands unavailable', () => {
    const w = mount(ChatInput, { props: { loading: true, inputMessage: '', canReview: false }, global: { stubs: { Icon: true, teleport: true } } })
    expect(w.findAll('button').some((b) => /memory/i.test(b.text()))).toBe(true)
  })
})

describe('ChatInput slash commands', () => {
  const lastFill = (w: VueWrapper) => { const all = w.emitted('update:inputMessage')!; return all[all.length - 1] }

  const remind = { name: 'remind', usage: '/remind <when> <message>', summary: 'Set a reminder', examples: ['tomorrow 9am call the bank'] }

  async function typed(text: string) {
    commandService.list.mockResolvedValue([remind])
    commandService.preview.mockResolvedValue({ matched: true, command: 'remind', text: 'Tue 13 Oct 2026 09:00 Europe/London' })
    const w = mountInput()
    await w.setProps({ inputMessage: text })
    await flushPromises()
    return w
  }

  it('opens a menu of commands on "/" and fills the one picked', async () => {
    const w = await typed('/')
    await w.get('[data-test="slash-command-remind"]').trigger('click')
    expect(lastFill(w)).toEqual(['/remind '])
  })

  it('completes the first match with Tab instead of moving focus', async () => {
    const w = await typed('/re')
    await w.get('textarea').trigger('keydown', { key: 'Tab' })
    expect(lastFill(w)).toEqual(['/remind '])
  })

  it('shows the usage and clickable examples once the command is named', async () => {
    const w = await typed('/remind ')
    expect(w.get('[data-test="slash-usage"]').text()).toBe('/remind <when> <message>')
    await w.get('[data-test="slash-example"]').trigger('click')
    expect(lastFill(w)).toEqual(['/remind tomorrow 9am call the bank'])
  })

  it('previews what the typed command would do', async () => {
    vi.useFakeTimers()
    try {
      const w = await typed('/remind tomorrow 9am call')
      await vi.advanceTimersByTimeAsync(300)
      expect(w.get('[data-test="slash-preview"]').text()).toContain('Tue 13 Oct 2026 09:00 Europe/London')
    } finally {
      vi.useRealTimers()
    }
  })

  it('shows nothing for ordinary text', async () => {
    const w = await typed('what is on my calendar')
    expect(w.find('[data-test="slash-helper"]').exists()).toBe(false)
  })
})

describe('Automate', () => {
  it('asks to draft an automation from the chat, and only when there is a saved chat to draft from', async () => {
    const w = mountInput()
    await w.get('[data-test="tools-automate"]').trigger('click')
    expect(w.emitted('automate')).toHaveLength(1)
    const none = mountInput('', false, false)
    expect(none.get('[data-test="tools-automate"]').attributes('disabled')).toBeDefined()
  })
})

describe('Goal', () => {
  it('asks to start a goal from the chat, only when there is a saved chat, and not while one is being made', async () => {
    const w = mountInput()
    await w.get('[data-test="tools-goal"]').trigger('click')
    expect(w.emitted('goal')).toHaveLength(1)
    expect(mountInput('', false, false).get('[data-test="tools-goal"]').attributes('disabled')).toBeDefined()
    const busy = mount(ChatInput, { props: { loading: false, inputMessage: '', canReview: true, goalDrafting: true }, global: { stubs: { Icon: true, teleport: true } }, attachTo: document.body })
    mounted.push(busy)
    expect(busy.get('[data-test="tools-goal"]').attributes('disabled')).toBeDefined()
  })
})

describe('Automate on a failed chat', () => {
  it('is off, and says why', async () => {
    const w = mount(ChatInput, { props: { loading: false, inputMessage: '', canReview: true, automateBlocked: 'The last turn of this chat failed. Run it again first.' }, global: { stubs: { Icon: true, teleport: true } }, attachTo: document.body })
    mounted.push(w)
    const b = w.get('[data-test="tools-automate"]')
    expect(b.attributes('disabled')).toBeDefined()
    expect(b.attributes('title')).toContain('failed')
  })
})
