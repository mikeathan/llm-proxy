// What the page reads from an experiment's code, which it never runs itself.

/** Whether its picture is a stage of the Lab's library, which can be of any size. */
export const hasStage = (code: string) => /\bstage[23]d\s*\(/.test(code)

/** The seed of an experiment's land, city and life, from 0 to 999: from its id, so that a change to it, or opening it again, leaves them as they were. */
export const labSeedOf = (id: string) => [...id].reduce((seed, c) => (seed * 31 + c.charCodeAt(0)) % 1000, 0)
