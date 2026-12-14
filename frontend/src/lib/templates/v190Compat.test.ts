import { describe, it, expect } from "vitest"
import fs from "node:fs"
import path from "node:path"

/**
 * gno v1.9.0 (#6208) refuses new packages that bind a builtin identifier or
 * `cur` at declaration scope. This regression check scans Memba's Gno template
 * generators so generated realms stay compatible with v1.9.0 deploy admission.
 */
const TEMPLATES_DIR = path.resolve(__dirname)

const FORBIDDEN_DECLARATION_RE =
    /^\s*(?:func|type|var|const)\s+(?:cur|len|cap|append|make|new|copy|delete|panic|recover|print|println|close|complex|real|imag|clear|min|max|string|int|int8|int16|int32|int64|uint|uint8|uint16|uint32|uint64|uintptr|byte|rune|float32|float64|bool|error|any|comparable|true|false|nil|iota)\b/m

function walkTemplateFiles(dir: string): string[] {
    const out: string[] = []
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
        const full = path.join(dir, entry.name)
        if (entry.isDirectory()) {
            out.push(...walkTemplateFiles(full))
        } else if (entry.name.endsWith(".ts") && !entry.name.endsWith(".test.ts")) {
            out.push(full)
        }
    }
    return out
}

describe("gno v1.9.0 (#6208) template builtin/cur declaration guard", () => {
    const files = walkTemplateFiles(TEMPLATES_DIR)

    it("discovers Memba Gno template generator files", () => {
        expect(files.length).toBeGreaterThan(0)
    })

    for (const file of files) {
        const rel = path.relative(TEMPLATES_DIR, file)
        it(`${rel} does not declare a top-level builtin name or cur`, () => {
            const src = fs.readFileSync(file, "utf8")
            expect(src).not.toMatch(FORBIDDEN_DECLARATION_RE)
        })
    }
})
