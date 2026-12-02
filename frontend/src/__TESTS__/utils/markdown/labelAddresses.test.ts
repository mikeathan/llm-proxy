import { describe, expect, it } from 'vitest'
import { labelAddresses } from '../../../utils/markdown/labelAddresses'

const labels = new Map([['192.168.50.125', 'Office NAS'], ['fe80::1', 'Router'], ['10.0.0.9', '<b>x</b> & "y"']])

describe('labelAddresses', () => {
  it('adds the owner\'s name after the first mention of a named address only', () => {
    const out = labelAddresses('<p>192.168.50.125 has port 22 open. 192.168.50.125 again.</p>', labels)
    expect(out).toBe('<p>192.168.50.125 <span class="device-label">(Office NAS)</span> has port 22 open. 192.168.50.125 again.</p>')
  })

  it('escapes the name, so a name is text and never markup', () => {
    expect(labelAddresses('<p>10.0.0.9</p>', labels)).toContain('(&lt;b&gt;x&lt;/b&gt; &amp; &quot;y&quot;)')
  })

  it('leaves code, ranges, longer numbers, unnamed addresses and tags alone', () => {
    const html = '<p><code>192.168.50.125</code> 192.168.50.0/24 1192.168.50.125 192.168.50.12 <a href="http://192.168.50.125/">admin</a></p>'
    expect(labelAddresses(html, labels)).toBe(html)
    expect(labelAddresses('<pre><code>ping 192.168.50.125</code></pre>', labels)).not.toContain('device-label')
  })

  it('labels an address at the end of a sentence and an IPv6 address in any case', () => {
    expect(labelAddresses('<p>It is 192.168.50.125.</p>', labels)).toContain('192.168.50.125 <span class="device-label">(Office NAS)</span>.')
    expect(labelAddresses('<p>FE80::1 answered</p>', labels)).toContain('FE80::1 <span class="device-label">(Router)</span>')
  })

  it('leaves a time of day alone', () => {
    expect(labelAddresses('<p>at 12:30:45</p>', labels)).toBe('<p>at 12:30:45</p>')
  })

  it('changes nothing without labels', () => {
    expect(labelAddresses('<p>192.168.50.125</p>', new Map())).toBe('<p>192.168.50.125</p>')
  })
})
