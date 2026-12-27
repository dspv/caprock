/**
 * The Claude models offered now, for tests: each family's id and its name as
 * the pickers write it. A test that needs "an Opus" takes it from here, so a
 * new model changes one list (lib/claudeModels.ts), not thirty assertions.
 */
import { MODELS, modelFamily } from '@/lib/claudeModels'

const of = (family: string) => {
  const [id, label] = MODELS.find(([v]) => modelFamily(v) === family)!
  return { id, name: label.split(' · ')[0]! }
}

export const OPUS = of('opus')
export const SONNET = of('sonnet')
export const HAIKU = of('haiku')
export const FABLE = of('fable')
