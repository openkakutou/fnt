#!/usr/bin/env node
// smoke.mjs loads the built module the way a browser does and calls writeTrueTypeDef and parseDef.
// Usage: node cmd/wasm/smoke.mjs [path/to/fnt.wasm]  (defaults to ./fnt.wasm)

import { execSync } from "node:child_process";
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");
const wasmPath = path.resolve(process.argv[2] || path.join(repoRoot, "fnt.wasm"));
const goroot = execSync("go env GOROOT").toString().trim();
await import(`file://${path.join(goroot, "lib", "wasm", "wasm_exec.js")}`);
const go = new globalThis.Go();
const { instance } = await WebAssembly.instantiate(readFileSync(wasmPath), go.importObject);
go.run(instance);

function assert(condition, message) {
	if (!condition) {
		console.error(`FAIL: ${message}`);
		process.exitCode = 1;
	} else {
		console.log(`ok - ${message}`);
	}
}

const fnt = globalThis.OpenKakutouFnt;
const written = fnt.writeTrueTypeDef(JSON.stringify({ file: "fonts/Arial.ttf", sizeX: 12, sizeY: 16, spacingX: -1, spacingY: 2, offsetX: 0, offsetY: -3, colors: 8 }));
assert(written.error === null && written.bytes instanceof Uint8Array, `writeTrueTypeDef gives the bytes of a .def (got: ${written.error})`);
const text = new TextDecoder().decode(written.bytes);
assert(text.startsWith("[Def]\nType = truetype\nFile = fonts/Arial.ttf\n"), "the definition is a [Def] section of Type truetype with its File");

const parsed = fnt.parseDef(written.bytes);
assert(parsed.error === null && parsed.font.type === "truetype" && parsed.font.file === "fonts/Arial.ttf" && parsed.font.sizeY === 16 &&
	parsed.font.spacingX === -1 && parsed.font.offsetY === -3 && parsed.font.colors === 8, "parseDef reads back what writeTrueTypeDef wrote");
const file = parsed.keyLines.find((k) => k.key === "file");
assert(file !== undefined && file.line === 3 && file.value === "fonts/Arial.ttf" && file.counts === true, "parseDef gives the line of each key (File is on line 3)");

assert(fnt.writeTrueTypeDef(JSON.stringify({ file: "a.png" })).error !== null, "writeTrueTypeDef refuses a File that is not a .ttf or .otf");
assert(fnt.writeTrueTypeDef("not json").error !== null, "writeTrueTypeDef reports bad JSON");
assert(fnt.parseDef().error !== null, "parseDef without an argument reports an error");
console.log(process.exitCode ? "\nsmoke test FAILED" : "\nsmoke test passed");
process.exit(process.exitCode ?? 0);
