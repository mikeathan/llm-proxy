import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import McpServerReads from '../../../components/agents/McpServerReads.vue'
import type { McpServer } from '../../../types/mcp'
import type { SourceTestAnswer } from '../../../types/panels'

const server = (over: Partial<McpServer> = {}): McpServer => ({
  name: 'nodeherder', url: 'http://192.168.50.241/api/mcp', enabled: true, trust: 'allow', auth_kind: 'none', has_secret: false, status: 'ready',
  tools: [{ name: 'guide' }, { name: 'list_integrations', description: 'List integrations.' }, { name: 'off', disabled: true },
    { name: 'query_device', params: [{ name: 'target_name', required: true, type: 'string', description: 'device name' }, { name: 'metrics', required: true, type: 'array' }, { name: 'aggregation', type: 'string' }] }], disabled_tools: ['off'], ...over,
})

const mountReads = (s: McpServer, extra: Record<string, unknown> = {}) =>
  mount(McpServerReads, { props: { server: s, busy: false, testing: false, test: null, ...extra }, global: { stubs: { Icon: true, ReadExplorer: true } } })

const typeInto = async (w: ReturnType<typeof mountReads>, test: string, value: string) => {
  await w.get(`[data-test="${test}"]`).setValue(value)
}

describe('McpServerReads', () => {
  it('says a server not on Allow keeps no usable reads, and offers no way to add one', () => {
    const w = mountReads(server({ trust: 'ask' }))
    expect(w.get('[data-test="mcp-reads-hint"]').text()).toContain('Set this server to Allow')
    expect(w.find('[data-test="mcp-read-add"]').exists()).toBe(false)
  })

  it('lists the saved reads with their tool and words', () => {
    const w = mountReads(server({ reads: [{ name: 'integrations', tool: 'list_integrations', about: 'Every integration' }] }))
    const row = w.get('[data-test="mcp-read-integrations"]').text()
    expect(row).toContain('integrations')
    expect(row).toContain('list_integrations')
    expect(row).toContain('Every integration')
  })

  it('offers only the tools that are on, never the guide, and saves a read with its arguments as an object', async () => {
    const w = mountReads(server({ reads: [{ name: 'old', tool: 'list_integrations' }] }))
    await w.get('[data-test="mcp-read-add"]').trigger('click')
    const options = w.findAll('[data-test="mcp-read-tool"] option').map((o) => o.text())
    expect(options.join('|')).toContain('list_integrations')
    expect(options.join('|')).not.toContain('guide')
    expect(options.join('|')).not.toContain('off')
    await typeInto(w, 'mcp-read-name', 'integrations')
    await w.get('[data-test="mcp-read-tool"]').setValue('list_integrations')
    await typeInto(w, 'mcp-read-args', '{"limit": 5}')
    await w.get('[data-test="mcp-read-editor"]').trigger('submit')
    const saved = w.emitted('save')?.[0]?.[0] as { name: string; tool: string; args?: unknown }[]
    expect(saved.map((r) => r.name)).toEqual(['old', 'integrations'])
    expect(saved[1]).toEqual({ name: 'integrations', tool: 'list_integrations', args: { limit: 5 } })
  })

  it('refuses arguments that are not one object, before anything is asked of the server', async () => {
    const w = mountReads(server())
    await w.get('[data-test="mcp-read-add"]').trigger('click')
    await typeInto(w, 'mcp-read-name', 'x')
    await w.get('[data-test="mcp-read-tool"]').setValue('list_integrations')
    await typeInto(w, 'mcp-read-args', '[1]')
    expect(w.text()).toContain('The arguments must be one JSON object')
    expect(w.get('[data-test="mcp-read-test"]').attributes('disabled')).toBeDefined()
    await w.get('[data-test="mcp-read-editor"]').trigger('submit')
    expect(w.emitted('save')).toBeUndefined()
  })

  it('refuses a name that is not a name, and one already taken', async () => {
    const w = mountReads(server({ reads: [{ name: 'taken', tool: 'list_integrations' }] }))
    await w.get('[data-test="mcp-read-add"]').trigger('click')
    await w.get('[data-test="mcp-read-tool"]').setValue('list_integrations')
    await typeInto(w, 'mcp-read-name', 'Bad Name')
    await w.get('[data-test="mcp-read-editor"]').trigger('submit')
    expect(w.text()).toContain('lower-case letters')
    await typeInto(w, 'mcp-read-name', 'taken')
    await w.get('[data-test="mcp-read-editor"]').trigger('submit')
    expect(w.text()).toContain('already saved')
    expect(w.emitted('save')).toBeUndefined()
  })

  it('asks the page to run the call once, with no name needed, and shows what came back', async () => {
    const test: SourceTestAnswer = { ok: false, problem: 'the tool\'s answer is not JSON' }
    const w = mountReads(server(), { test })
    await w.get('[data-test="mcp-read-add"]').trigger('click')
    await w.get('[data-test="mcp-read-tool"]').setValue('list_integrations')
    await w.get('[data-test="mcp-read-test"]').trigger('click')
    expect(w.emitted('try')?.[0]?.[0]).toEqual({ name: 'try', tool: 'list_integrations' })
    expect(w.get('[data-test="source-test"]').text()).toContain('not JSON')
  })

  it('removes a read by saving the list without it', async () => {
    const w = mountReads(server({ reads: [{ name: 'a', tool: 'list_integrations' }, { name: 'b', tool: 'list_integrations' }] }))
    await w.get('[data-test="mcp-read-a"] [data-test="mcp-read-remove"]').trigger('click')
    expect((w.emitted('save')?.[0]?.[0] as { name: string }[]).map((r) => r.name)).toEqual(['b'])
  })

  it('shows the arguments the chosen tool takes, and fills an empty argument box with the required ones', async () => {
    const w = mountReads(server())
    await w.get('[data-test="mcp-read-add"]').trigger('click')
    await w.get('[data-test="mcp-read-tool"]').setValue('query_device')
    const params = w.get('[data-test="mcp-read-params"]').text()
    expect(params).toContain('target_name')
    expect(params).toContain('required')
    expect(params).toContain('device name')
    expect(params).toContain('aggregation')
    const box = w.get('[data-test="mcp-read-args"]').element as HTMLTextAreaElement
    expect(JSON.parse(box.value)).toEqual({ target_name: '', metrics: [] })
  })

  it('does not overwrite arguments the owner already typed when the tool changes', async () => {
    const w = mountReads(server())
    await w.get('[data-test="mcp-read-add"]').trigger('click')
    await typeInto(w, 'mcp-read-args', '{"keep": 1}')
    await w.get('[data-test="mcp-read-tool"]').setValue('query_device')
    expect((w.get('[data-test="mcp-read-args"]').element as HTMLTextAreaElement).value).toBe('{"keep": 1}')
  })
})
