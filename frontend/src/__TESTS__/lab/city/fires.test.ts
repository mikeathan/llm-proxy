import { Scene } from 'three'
import { describe, expect, it } from 'vitest'
import { cityFires } from '../../../lab/city/fires'
import type { LabStage } from '../../../types/lab'
import type { LabCityBuilding } from '../../../types/lab/city'

const houses = Array.from({ length: 60 }, (_v, index) => ({ index, x: index * 20, z: 0, width: 8, depth: 8, stands: 10, height: 10 }) as LabCityBuilding)

describe('houses that burn', () => {
  it('says which it set alight: only some of many, so that only those blacken', () => {
    const fires = cityFires({ scene: new Scene() } as unknown as LabStage, 1)
    const lit = fires.light(houses)
    expect([lit.length, fires.burning]).toEqual([9, 9])
    expect(fires.light(lit)).toEqual([])
  })

  it('sets nothing alight without air', () => {
    const scene = new Scene()
    scene.userData.vacuum = true
    expect(cityFires({ scene } as unknown as LabStage, 1).light(houses)).toEqual([])
  })
})
