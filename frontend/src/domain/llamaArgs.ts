import type { LlamaArg, LlamaArgProblem, LlamaCommonField, LlamaOption } from "../types/llama";

// The rules of llama-server arguments: reading and writing them as text, changing one without touching the others, and finding what would
// stop the server or not do what it says. The list of strings is the only copy; every field of the editor is a view over it.

/** The settings most models need, in the order they matter. */
export const COMMON_FIELDS: readonly LlamaCommonField[] = [
  { flags: ["-c", "--ctx-size"], label: "Context size", hint: "Tokens the model keeps in view, shared by its slots. 0 = all it was trained for." },
  { flags: ["-ngl", "--gpu-layers", "--n-gpu-layers"], label: "GPU layers", hint: "How many layers go on the GPU: a number, auto or all." },
  { flags: ["-np", "--parallel"], label: "Parallel slots", hint: "Requests answered at once. Each slot takes a share of the context." },
  { flags: ["-fa", "--flash-attn"], label: "Flash attention", hint: "Less memory for the context, on GPUs that support it." },
  { flags: ["-ctk", "--cache-type-k"], label: "KV cache keys", hint: "q8_0 takes about half the memory of f16." },
  { flags: ["-ctv", "--cache-type-v"], label: "KV cache values", hint: "A quantized type needs flash attention." },
  { flags: ["-lm", "--load-mode"], label: "Load mode", hint: "How the file is read into memory." },
  { flags: ["-t", "--threads"], label: "CPU threads", hint: "For the layers that stay on the CPU." },
  { flags: ["-b", "--batch-size"], label: "Batch size", hint: "Prompt tokens read in one go." },
];

// The server refuses these too (launch_args.go): the app sets them, and a second one would win.
const MANAGED: Record<string, string> = {
  "-m": "the model's file",
  "--model": "the model's file",
  "--host": "Model host IP on the Engine tab",
  "--port": "the model's port",
};
/** Arguments newer versions dropped, with what does the same now. */
const REPLACED: Record<string, [string, string]> = {
  "--mlock": ["--load-mode", "mmap+mlock"],
  "--no-mmap": ["--load-mode", "none"],
};
const FLAG = /^--?[A-Za-z]/;
const PLAIN = /^[^\s'"\\]+$/;
const QUOTED = /^(["'])([\s\S]*)\1$/;
const MAX_RESULTS = 8;
const REMOVE = "Remove it";

// ── Text ─────────────────────────────────────────────────────────────────

/**
 * Splits text into arguments the way a shell does: quotes group words, and a backslash keeps a space, a quote or another backslash, or joins
 * two lines. Any other backslash stays, so a Windows path survives.
 */
export function parseArgs(text: string): string[] {
  const out: string[] = [];
  let word: string | null = null;
  let quote = "";
  for (let i = 0; i < text.length; i++) {
    const c = text[i]!;
    const next = text[i + 1] ?? "";
    if (c === "\\" && quote !== "'" && next && (quote ? '"\\' : " \t\n'\"\\").includes(next)) {
      i++;
      if (next !== "\n") word = (word ?? "") + next;
    } else if (quote) {
      if (c === quote) quote = "";
      else word += c;
    } else if (c === '"' || c === "'") {
      quote = c;
      word ??= "";
    } else if (/\s/.test(c)) {
      if (word !== null) out.push(word);
      word = null;
    } else {
      word = (word ?? "") + c;
    }
  }
  if (word !== null) out.push(word);
  return out;
}

const quoteArg = (arg: string): string => {
  if (PLAIN.test(arg)) return arg;
  return arg.includes("'") ? `"${arg.replace(/["\\]/g, "\\$&")}"` : `'${arg}'`;
};

/** The arguments as text, one flag with its values on each line. */
export const formatArgs = (args: readonly string[]): string => groupArgs(args).map((a) => (a.flag ? [a.flag, ...a.values] : a.values).map(quoteArg).join(" ")).join("\n");

// ── One argument ─────────────────────────────────────────────────────────

/** Each flag with what follows it. "-1" is a value, not a flag. */
export function groupArgs(args: readonly string[]): LlamaArg[] {
  const out: LlamaArg[] = [];
  for (const arg of args) {
    const last = out[out.length - 1];
    if (FLAG.test(arg)) out.push({ flag: arg, values: [] });
    else if (last) last.values.push(arg);
    else out.push({ flag: "", values: [arg] });
  }
  return out;
}

const flatten = (groups: readonly LlamaArg[]): string[] => groups.flatMap((g) => (g.flag ? [g.flag, ...g.values] : g.values));
const lastIndexOf = (groups: readonly LlamaArg[], flags: readonly string[]) => groups.map((g) => flags.includes(g.flag)).lastIndexOf(true);

/** The value in effect: the last one, as llama-server reads them. Empty when it is not set. */
export function argValue(args: readonly string[], flags: readonly string[]): string {
  const groups = groupArgs(args);
  return groups[lastIndexOf(groups, flags)]?.values[0] ?? "";
}

/** The arguments with this one set (in place when it is there, else at the end), or without it when the value is blank. */
export function setArgValue(args: readonly string[], flags: readonly string[], value: string): string[] {
  const groups = groupArgs(args);
  const at = lastIndexOf(groups, flags);
  const text = value.trim();
  const kept = groups.filter((g, i) => !flags.includes(g.flag) || (i === at && !!text)).map((g) => (flags.includes(g.flag) ? { ...g, values: [text] } : g));
  if (text && at < 0) kept.push({ flag: flags[flags.length - 1]!, values: [text] });
  return flatten(kept);
}

/** The arguments that have no field of their own, with their place among all of them. */
export const otherArgs = (args: readonly string[], fields: readonly LlamaCommonField[]): { index: number; arg: LlamaArg }[] =>
  groupArgs(args)
    .map((arg, index) => ({ index, arg }))
    .filter(({ arg }) => !fields.some((f) => f.flags.includes(arg.flag)));

const replaceGroup = (args: readonly string[], index: number, ...next: LlamaArg[]): string[] => {
  const groups = groupArgs(args);
  groups.splice(index, 1, ...next);
  return flatten(groups);
};

export const removeArg = (args: readonly string[], index: number): string[] => replaceGroup(args, index);

export const setArgValues = (args: readonly string[], index: number, values: string[]): string[] => replaceGroup(args, index, { flag: groupArgs(args)[index]!.flag, values });

export const optionOf = (options: readonly LlamaOption[], flag: string): LlamaOption | undefined => options.find((o) => o.flags.includes(flag));

// ── What is wrong ────────────────────────────────────────────────────────

/** The value inside quote marks that were saved as part of it, or null when there are none. */
function unquoted(value: string): string | null {
  const m = QUOTED.exec(value);
  if (!m) return null;
  try {
    const inner: unknown = JSON.parse(value);
    if (typeof inner === "string") return inner;
  } catch {
    // Not a JSON string: only the outer marks go.
  }
  return m[2]!;
}

/** A flag this version does not take: its replacement, its value split off, or gone. */
function unknownFlag(args: readonly string[], index: number, { flag, values }: LlamaArg, options: readonly LlamaOption[]): Omit<LlamaArgProblem, "key"> {
  const refused = `The installed llama-server does not know ${flag} and will not start with it.`;
  const [newFlag, newValue] = REPLACED[flag] ?? [];
  if (newFlag && newValue && optionOf(options, newFlag)?.choices?.includes(newValue)) {
    return { message: refused, fix: { label: `Use ${newFlag} ${newValue}`, args: replaceGroup(args, index, { flag: newFlag, values: [newValue] }) } };
  }
  const eq = flag.indexOf("=");
  if (eq > 0 && optionOf(options, flag.slice(0, eq))) {
    return { message: `llama-server wants a space, not =, in ${flag}.`, fix: { label: "Split it", args: replaceGroup(args, index, { flag: flag.slice(0, eq), values: [flag.slice(eq + 1), ...values] }) } };
  }
  return { message: refused, fix: { label: REMOVE, args: removeArg(args, index) } };
}

function problemOf(args: readonly string[], groups: readonly LlamaArg[], index: number, options: readonly LlamaOption[]): Omit<LlamaArgProblem, "key"> | null {
  const { flag, values } = groups[index]!;
  const without = { label: REMOVE, args: removeArg(args, index) };
  if (!flag) return { message: `“${values.join(" ")}” belongs to no argument.`, fix: without };
  if (MANAGED[flag]) return { message: `${flag} cannot be set here: it comes from ${MANAGED[flag]}.`, fix: without };

  const bare = values.map(unquoted);
  if (bare.some((v) => v !== null)) {
    return { message: `The value of ${flag} has quote marks around it that llama-server reads as part of the value.`, fix: { label: "Take them off", args: setArgValues(args, index, values.map((v, i) => bare[i] ?? v)) } };
  }

  const option = optionOf(options, flag);
  if (options.length && !option) return unknownFlag(args, index, groups[index]!, options);
  const spellings = option?.flags ?? [flag];
  if (lastIndexOf(groups, spellings) > index) return { message: `${flag} is set more than once; only the last one counts.`, fix: { label: "Keep the last", args: removeArg(args, index) } };
  if (option?.value && !values[0]) return { message: `${flag} needs a value.` };
  if (option && !option.value && values.length) return { message: `${flag} takes no value, so “${values.join(" ")}” stops llama-server.`, fix: { label: "Remove the value", args: setArgValues(args, index, []) } };
  return null;
}

/** Everything wrong with the arguments, one problem for each at most. Without the installed options only what is always wrong is found. */
export function argProblems(args: readonly string[], options: readonly LlamaOption[]): LlamaArgProblem[] {
  const groups = groupArgs(args);
  return groups.flatMap((g, i) => {
    const problem = problemOf(args, groups, i, options);
    return problem ? [{ key: `${i}:${g.flag}`, ...problem }] : [];
  });
}

// ── Adding one ───────────────────────────────────────────────────────────

/** Options that match the text, by flag first and then by description; not those already set, set by the app, or with a field of their own. */
export function searchOptions(options: readonly LlamaOption[], text: string, args: readonly string[], fields: readonly LlamaCommonField[]): LlamaOption[] {
  const q = text.trim().toLowerCase();
  if (!q) return [];
  const taken = new Set([...groupArgs(args).map((g) => g.flag), ...Object.keys(MANAGED), ...fields.flatMap((f) => f.flags)]);
  const free = options.filter((o) => !o.flags.some((f) => taken.has(f)));
  const byFlag = free.filter((o) => o.flags.some((f) => f.toLowerCase().includes(q)));
  const byHelp = free.filter((o) => !byFlag.includes(o) && o.help.toLowerCase().includes(q));
  return [...byFlag, ...byHelp].slice(0, MAX_RESULTS);
}

/** What llama-server does when an option is not set, in its own words: "-1, -1 = auto" is auto. */
export const optionDefault = (option: LlamaOption): string => /^(\S+), \1 = (.+)$/.exec(option.default ?? "")?.[2] ?? option.default ?? "";

/** The spelling written for an option: its first long one. */
export const preferredFlag = (option: LlamaOption): string => option.flags.find((f) => f.startsWith("--")) ?? option.flags[0] ?? "";
