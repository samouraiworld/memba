import { describe, it, expect } from "vitest"
import { generateDAOCode } from "../daoTemplate"
import { generateAgentRegistryCode } from "../agentTemplate"
import { defaultBoardConfig, generateBoardCode } from "../boardTemplate"
import { defaultChannelConfig, generateChannelCode } from "../channelTemplate"
import { generateEscrowCode } from "../escrowTemplate"

/**
 * gno v1.9.0 (#6208) refuses new packages that bind a builtin identifier or
 * `cur` at package declaration scope. This test renders Memba's Gno template
 * generators and parses their generated Gno output at package scope (tracking
 * brace depth, comments/strings, and grouped var/const/type blocks).
 */
const FORBIDDEN_DECL_NAMES = new Set([
    "cur",
    "len",
    "cap",
    "append",
    "make",
    "new",
    "copy",
    "delete",
    "panic",
    "recover",
    "print",
    "println",
    "close",
    "complex",
    "real",
    "imag",
    "clear",
    "min",
    "max",
    "string",
    "int",
    "int8",
    "int16",
    "int32",
    "int64",
    "uint",
    "uint8",
    "uint16",
    "uint32",
    "uint64",
    "uintptr",
    "byte",
    "rune",
    "float32",
    "float64",
    "bool",
    "error",
    "any",
    "comparable",
    "true",
    "false",
    "nil",
    "iota",
])

/** Strip Go/Gno comments and string/rune literals while preserving newlines. */
function stripGnoCommentsAndStrings(src: string): string {
    let out = ""
    let i = 0
    while (i < src.length) {
        const c = src[i]
        const next = src[i + 1]
        if (c === "/" && next === "/") {
            i += 2
            while (i < src.length && src[i] !== "\n") i++
            continue
        }
        if (c === "/" && next === "*") {
            i += 2
            while (i < src.length && !(src[i] === "*" && src[i + 1] === "/")) {
                if (src[i] === "\n") out += "\n"
                i++
            }
            i += 2
            continue
        }
        if (c === "`") {
            out += " "
            i++
            while (i < src.length && src[i] !== "`") {
                if (src[i] === "\n") out += "\n"
                i++
            }
            i++
            continue
        }
        if (c === '"' || c === "'") {
            const quote = c
            out += " "
            i++
            while (i < src.length && src[i] !== quote) {
                if (src[i] === "\\") i++
                if (src[i] === "\n") out += "\n"
                i++
            }
            i++
            continue
        }
        out += c
        i++
    }
    return out
}

function extractDeclaredIdents(spec: string, kind: "var" | "const" | "type"): string[] {
    const trimmed = spec.trim()
    if (!trimmed || trimmed.startsWith(")")) return []
    if (kind === "type") {
        const m = /^([A-Za-z_][A-Za-z0-9_]*)\b/.exec(trimmed)
        return m ? [m[1]] : []
    }
    // var/const spec: "a, b Type = ..." or "a = ..."
    const lhs = trimmed.split("=")[0].trim()
    const m = /^([A-Za-z_][A-Za-z0-9_]*(?:\s*,\s*[A-Za-z_][A-Za-z0-9_]*)*)/.exec(lhs)
    if (!m) return []
    return m[1].split(",").map((s) => s.trim()).filter(Boolean)
}

function findPackageLevelForbiddenDecls(gnoSource: string): string[] {
    const clean = stripGnoCommentsAndStrings(gnoSource)
    const lines = clean.split("\n")
    const hits: string[] = []
    let braceDepth = 0
    let parenDepth = 0
    let groupKind: "var" | "const" | "type" | null = null

    for (let idx = 0; idx < lines.length; idx++) {
        const line = lines[idx]
        const trimmed = line.trim()

        if (braceDepth === 0 && trimmed.length > 0) {
            if (groupKind !== null && parenDepth === 1) {
                if (!trimmed.startsWith(")")) {
                    for (const name of extractDeclaredIdents(trimmed, groupKind)) {
                        if (FORBIDDEN_DECL_NAMES.has(name)) {
                            hits.push(`line ${idx + 1}: ${groupKind} ${name}`)
                        }
                    }
                }
            } else if (groupKind === null && parenDepth === 0) {
                const groupMatch = /^(var|const|type)\s*\((.*)$/.exec(trimmed)
                if (groupMatch) {
                    const kind = groupMatch[1] as "var" | "const" | "type"
                    const rest = groupMatch[2].trim()
                    if (rest && !rest.startsWith(")")) {
                        for (const name of extractDeclaredIdents(rest.replace(/\).*$/, ""), kind)) {
                            if (FORBIDDEN_DECL_NAMES.has(name)) {
                                hits.push(`line ${idx + 1}: ${kind} ${name}`)
                            }
                        }
                    }
                    groupKind = kind
                } else {
                    const singleMatch = /^(var|const|type)\s+(.+)$/.exec(trimmed)
                    if (singleMatch) {
                        const kind = singleMatch[1] as "var" | "const" | "type"
                        for (const name of extractDeclaredIdents(singleMatch[2], kind)) {
                            if (FORBIDDEN_DECL_NAMES.has(name)) {
                                hits.push(`line ${idx + 1}: ${kind} ${name}`)
                            }
                        }
                    } else {
                        // Top-level function declaration (exclude receiver methods: `func (r T) Name(...)`)
                        const funcMatch = /^func\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:\[|\()/.exec(trimmed)
                        if (funcMatch && FORBIDDEN_DECL_NAMES.has(funcMatch[1])) {
                            hits.push(`line ${idx + 1}: func ${funcMatch[1]}`)
                        }
                    }
                }
            }
        }

        for (const ch of line) {
            if (ch === "{") braceDepth++
            else if (ch === "}") braceDepth = Math.max(0, braceDepth - 1)
            else if (ch === "(") parenDepth++
            else if (ch === ")") {
                parenDepth = Math.max(0, parenDepth - 1)
                if (parenDepth === 0 && braceDepth === 0) {
                    groupKind = null
                }
            }
        }
    }

    return hits
}

const SAMPLE_ADDR_1 = "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"
const SAMPLE_ADDR_2 = "g1us8428u2a5satrlxzagqqa5m6vmuze025anjlj"

describe("gno v1.9.0 (#6208) generated Gno package-scope builtin/cur guard", () => {
    it("catches grouped package-level var/const declarations of cur or builtins", () => {
        const badGno = `package bad
var (
    ok = helper()
    cur = "shadow"
    a, len = 1, 2
)
const (
    min = 0
)
func append() {}
`
        expect(findPackageLevelForbiddenDecls(badGno)).toEqual([
            "line 4: var cur",
            "line 5: var len",
            "line 8: const min",
            "line 10: func append",
        ])
    })

    it("does not flag function-local declarations or receiver methods", () => {
        const okGno = `package good
type Box struct{}
func (b *Box) len() int {
    var cur = 1
    const max = 2
    return cur + max
}
`
        expect(findPackageLevelForbiddenDecls(okGno)).toEqual([])
    })

    it("DAO v2 generated realm passes v1.9.0 package-scope guard", () => {
        const gno = generateDAOCode({
            name: "Samourai Test DAO",
            description: "Compat check for v1.9.0",
            realmPath: "gno.land/r/samcrew/v190_dao",
            members: [
                { address: SAMPLE_ADDR_1, power: 1, roles: ["admin"] },
                { address: SAMPLE_ADDR_2, power: 1, roles: ["member"] },
            ],
            threshold: 51,
            quorum: 50,
            votingPeriodSeconds: 86400,
            executionDelaySeconds: 3600,
            executionWindowSeconds: 86400,
            proposalCategories: ["governance"],
            roles: ["admin", "member"],
        })
        expect(gno).toContain("package v190_dao")
        expect(findPackageLevelForbiddenDecls(gno)).toEqual([])
    })

    it("Agent Registry generated realm passes v1.9.0 package-scope guard", () => {
        const gno = generateAgentRegistryCode({
            realmPath: "gno.land/r/samcrew/v190_agents",
            name: "V190 Agents",
            description: "Compat check",
            adminAddress: SAMPLE_ADDR_1,
        })
        expect(gno).toContain("package v190_agents")
        expect(findPackageLevelForbiddenDecls(gno)).toEqual([])
    })

    it("Board generated realm passes v1.9.0 package-scope guard", () => {
        const cfg = defaultBoardConfig("gno.land/r/samcrew/v190_dao", "V190 DAO")
        const gno = generateBoardCode(cfg)
        expect(gno).toContain("package ")
        expect(findPackageLevelForbiddenDecls(gno)).toEqual([])
    })

    it("Channel generated realm passes v1.9.0 package-scope guard", () => {
        const cfg = defaultChannelConfig("gno.land/r/samcrew/v190_dao", "V190 DAO")
        const gno = generateChannelCode(cfg)
        expect(gno).toContain("package ")
        expect(findPackageLevelForbiddenDecls(gno)).toEqual([])
    })

    it("Escrow generated realm passes v1.9.0 package-scope guard", () => {
        const gno = generateEscrowCode({
            realmPath: "gno.land/r/samcrew/v190_escrow",
            adminAddress: SAMPLE_ADDR_1,
            platformFeePercent: 2,
            cancellationFeePercent: 5,
            autoRefundBlocks: 864000,
            feeRecipient: SAMPLE_ADDR_2,
        })
        expect(gno).toContain("package v190_escrow")
        expect(findPackageLevelForbiddenDecls(gno)).toEqual([])
    })
})
