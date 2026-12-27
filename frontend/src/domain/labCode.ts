// What the page reads from an experiment's code, which it never runs itself.

/** Whether its picture is a stage of the Lab's library, which can be of any size. */
export const hasStage = (code: string) => /\bstage[23]d\s*\(/.test(code)
