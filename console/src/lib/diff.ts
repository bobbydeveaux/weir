// The difference between two texts, line by line: what a draft adds to the
// live version of its workflow and what it takes away.

export interface DiffLine {
	/** '+' added, '-' removed, ' ' unchanged. */
	sign: '+' | '-' | ' ';
	text: string;
}

/** Lines of `after` against `before`, by the longest run of lines they share. */
export function diffLines(before: string, after: string): DiffLine[] {
	const a = before.split('\n');
	const b = after.split('\n');
	// lcs[i][j] is the length of the longest common run of a[i:] and b[j:].
	const lcs: number[][] = Array.from({ length: a.length + 1 }, () => new Array<number>(b.length + 1).fill(0));
	for (let i = a.length - 1; i >= 0; i--) {
		for (let j = b.length - 1; j >= 0; j--) {
			lcs[i][j] = a[i] === b[j] ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
		}
	}
	const out: DiffLine[] = [];
	let i = 0;
	let j = 0;
	while (i < a.length && j < b.length) {
		if (a[i] === b[j]) {
			out.push({ sign: ' ', text: a[i] });
			i++;
			j++;
		} else if (lcs[i + 1][j] >= lcs[i][j + 1]) {
			out.push({ sign: '-', text: a[i++] });
		} else {
			out.push({ sign: '+', text: b[j++] });
		}
	}
	while (i < a.length) out.push({ sign: '-', text: a[i++] });
	while (j < b.length) out.push({ sign: '+', text: b[j++] });
	return out;
}

/** What a workflow's steps name: its handlers, connections and prompts, read from the YAML. */
export function uses(yaml: string): { handlers: string[]; connections: string[]; prompts: string[] } {
	const find = (key: string) => {
		const found = new Set<string>();
		for (const m of yaml.matchAll(new RegExp(`^\\s*(?:- )?${key}:\\s*["']?([\\w.@-]+)["']?\\s*(?:#.*)?$`, 'gm'))) found.add(m[1]);
		return [...found].sort();
	};
	return {
		handlers: [...new Set([...find('handler'), ...find('compensate')])].sort(),
		connections: find('connection'),
		prompts: [...new Set([...find('prompt'), ...find('template')])].sort()
	};
}
