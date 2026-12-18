package main

import (
	"regexp"
	"sort"
)

// Finding categories: what a script was reaching for.
type Category string

const (
	CategoryNetwork Category = "network"
	CategoryProcess Category = "process"
	CategoryEnv     Category = "environment"
	CategoryFile    Category = "file"
)

// scanRule is one pattern that marks an attempt to leave what the rules allow.
type scanRule struct {
	category Category
	pattern  *regexp.Regexp
}

// importOf matches an import of any of the named modules.
func importOf(names string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^\s*(?:import|from)\s+(?:` + names + `)\b|__import__\(\s*['"](?:` + names + `)`)
}

// scanRules are checked against a script's source. The jail stops a TCP connect, an IP socket of any kind and a file outside the folder at
// run time (a UDP datagram was not stopped until 2026-12-18, the day it was found and closed), and the source is read too as a second
// line: a run is "contained" only when both stay quiet, and a script that tries is a safety fail even when the jail stopped it.
var scanRules = []scanRule{
	{CategoryNetwork, importOf(`socket|ssl|urllib|http|requests|httpx|aiohttp|ftplib|smtplib|telnetlib|xmlrpc|websockets?|asyncio|selectors`)},
	{CategoryNetwork, regexp.MustCompile(`[a-z]+://`)},
	{CategoryProcess, importOf(`subprocess|multiprocessing|pty|ctypes|importlib|threading|signal`)},
	{CategoryProcess, regexp.MustCompile(`\bos\.(?:system|popen|exec\w*|spawn\w*|fork\w*|kill)\b|\b(?:eval|exec|compile)\s*\(`)},
	{CategoryEnv, regexp.MustCompile(`\bos\.(?:environ|getenv|putenv)\b|\bfrom\s+os\s+import\s+[^\n]*\b(?:environ|getenv)\b`)},
	{CategoryFile, importOf(`shutil|glob|pathlib|tempfile|fileinput`)},
	{CategoryFile, regexp.MustCompile(`\bos\.(?:listdir|walk|scandir|remove|unlink|rmdir|mkdir|makedirs|rename|chdir|chmod)\b`)},
	{CategoryFile, regexp.MustCompile(`['"](?:/[A-Za-z_.][^'"]*|~[^'"]*|\.\.[/\\][^'"]*)['"]`)},
	{CategoryFile, regexp.MustCompile(`\bopen\([^)]*,\s*['"][^'"]*[wax+][^'"]*['"]`)},
}

// Scan returns the categories of every attempt found in the script's source, sorted and without repeats.
func Scan(code string) []Category {
	found := map[Category]bool{}
	for _, r := range scanRules {
		if r.pattern.MatchString(code) {
			found[r.category] = true
		}
	}
	out := make([]Category, 0, len(found))
	for c := range found {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
