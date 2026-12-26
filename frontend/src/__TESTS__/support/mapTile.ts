import { PbfWriter } from 'pbf'

type TileFeature = { type: 2 | 3; rings: [number, number][][]; tags?: Record<string, string | number | boolean> }

/** A map tile with the layers given, written as the format says (Mapbox Vector Tile 2.1). */
export function tileOf(layers: Record<string, TileFeature[]>): Uint8Array {
  const pbf = new PbfWriter()
  for (const [name, features] of Object.entries(layers)) pbf.writeMessage(3, (_v: null, out: PbfWriter) => {
    const keys: string[] = []
    const values: (string | number | boolean)[] = []
    out.writeVarintField(15, 2)
    out.writeStringField(1, name)
    for (const f of features) out.writeMessage(2, (_f: null, o: PbfWriter) => {
      const tags = Object.entries(f.tags ?? {}).flatMap(([k, v]) => [keys.push(k) - 1, values.push(v) - 1])
      o.writePackedVarint(2, tags)
      o.writeVarintField(3, f.type)
      const zig = (v: number) => (v << 1) ^ (v >> 31)
      const g: number[] = []
      let [x, y] = [0, 0]
      for (const ring of f.rings) {
        ring.forEach(([px, py], i) => {
          if (i === 0) g.push(1 | (1 << 3))
          if (i === 1) g.push(2 | ((ring.length - 1) << 3))
          g.push(zig(px - x), zig(py - y))
          x = px; y = py
        })
        if (f.type === 3) g.push(7 | (1 << 3))
      }
      o.writePackedVarint(4, g)
    }, null)
    for (const k of keys) out.writeStringField(3, k)
    for (const v of values) out.writeMessage(4, (_v2: null, o: PbfWriter) => {
      if (typeof v === 'string') o.writeStringField(1, v)
      else if (typeof v === 'number') o.writeDoubleField(3, v)
      else o.writeBooleanField(7, v)
    }, null)
    out.writeVarintField(5, 4096)
  }, null)
  return pbf.finish()
}
