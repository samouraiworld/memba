import { describe, it, expect } from "vitest"
import { generateDAOCode } from "../daoTemplate"
import { generateAgentRegistryCode } from "../agentTemplate"
import { defaultBoardConfig, generateBoardCode } from "../boardTemplate"
import { defaultChannelConfig, generateChannelCode } from "../channelTemplate"
import { generateEscrowCode } from "../escrowTemplate"

/**
 * gno v1.9.0 (#6208) refuses new packages that bind a builtin identifier or
 * `cur` at package declaration scope. This test renders Memba's Gno template
 * generators and parses their generated Gno output using a lightweight Go/Gno
 * lexer with automatic semicolon insertion (ASI) so semicolon-separated specs
 * and multi-line RHS continuations are handled accurately.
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

const GO_KEYWORDS = new Set([
    "break", "case", "chan", "const", "continue", "default", "defer", "else",
    "fallthrough", "for", "func", "go", "goto", "if", "import", "interface",
    "map", "package", "range", "return", "select", "struct", "switch", "type", "var",
])

const ASI_KEYWORDS = new Set(["break", "continue", "fallthrough", "return"])

interface Token {
    kind: "ident" | "lit" | "op" | "semi"
    text: string
    line: number
}

function canTriggerASI(tok: Token | undefined): boolean {
    if (!tok) return false
    if (tok.kind === "ident") {
        return !GO_KEYWORDS.has(tok.text) || ASI_KEYWORDS.has(tok.text)
    }
    if (tok.kind === "lit") return true
    return tok.text === ")" || tok.text === "]" || tok.text === "}" || tok.text === "++" || tok.text === "--"
}

const UNICODE_IDENT_START_RE = /^[\p{L}_]/u
const UNICODE_IDENT_RE = /[\p{L}_][\p{L}\p{Nd}_]*/uy

function tokenizeGno(src: string): Token[] {
    const tokens: Token[] = []
    let i = 0
    let line = 1

    const pushSemiIfASI = (semiLine: number) => {
        if (canTriggerASI(tokens[tokens.length - 1])) {
            tokens.push({ kind: "semi", text: ";", line: semiLine })
        }
    }

    while (i < src.length) {
        const c = src[i]
        const next = src[i + 1]

        if (c === " " || c === "\t" || c === "\r") {
            i++
            continue
        }
        if (c === "\n") {
            pushSemiIfASI(line)
            line++
            i++
            continue
        }
        if (c === "/" && next === "/") {
            i += 2
            while (i < src.length && src[i] !== "\n") i++
            continue
        }
        if (c === "/" && next === "*") {
            const startLine = line
            let sawNewline = false
            i += 2
            while (i < src.length && !(src[i] === "*" && src[i + 1] === "/")) {
                if (src[i] === "\n") {
                    line++
                    sawNewline = true
                }
                i++
            }
            i += 2
            if (sawNewline) pushSemiIfASI(startLine)
            continue
        }
        if (c === "`") {
            const startLine = line
            i++
            while (i < src.length && src[i] !== "`") {
                if (src[i] === "\n") line++
                i++
            }
            i++
            tokens.push({ kind: "lit", text: "``", line: startLine })
            continue
        }
        if (c === '"' || c === "'") {
            const quote = c
            const startLine = line
            i++
            while (i < src.length && src[i] !== quote) {
                if (src[i] === "\\") i++
                if (src[i] === "\n") line++
                i++
            }
            i++
            tokens.push({ kind: "lit", text: quote + quote, line: startLine })
            continue
        }
        if (UNICODE_IDENT_START_RE.test(src.slice(i, i + 2))) {
            UNICODE_IDENT_RE.lastIndex = i
            const m = UNICODE_IDENT_RE.exec(src)
            if (m) {
                tokens.push({ kind: "ident", text: m[0], line })
                i += m[0].length
                continue
            }
        }
        if (c >= "0" && c <= "9") {
            while (i < src.length && /[0-9A-Za-z_.]/.test(src[i])) i++
            tokens.push({ kind: "lit", text: "0", line })
            continue
        }
        if (c === ";") {
            tokens.push({ kind: "semi", text: ";", line })
            i++
            continue
        }
        if ((c === "+" && next === "+") || (c === "-" && next === "-") || (c === ":" && next === "=")) {
            tokens.push({ kind: "op", text: c + next, line })
            i += 2
            continue
        }
        tokens.push({ kind: "op", text: c, line })
        i++
    }
    pushSemiIfASI(line)
    return tokens
}

function skipBalanced(tokens: Token[], startIdx: number, open: string, close: string): number {
    let depth = 0
    let i = startIdx
    while (i < tokens.length) {
        if (tokens[i].text === open) depth++
        else if (tokens[i].text === close) {
            depth--
            if (depth === 0) return i + 1
        }
        i++
    }
    return tokens.length
}

function skipToDeclEnd(tokens: Token[], startIdx: number, stopAtCloseParen: boolean): number {
    let brace = 0
    let paren = 0
    let bracket = 0
    let i = startIdx
    while (i < tokens.length) {
        const t = tokens[i]
        if (t.text === "{") brace++
        else if (t.text === "}") brace = Math.max(0, brace - 1)
        else if (t.text === "(") paren++
        else if (t.text === ")") {
            if (stopAtCloseParen && brace === 0 && paren === 0 && bracket === 0) {
                return i
            }
            paren = Math.max(0, paren - 1)
        } else if (t.text === "[") bracket++
        else if (t.text === "]") bracket = Math.max(0, bracket - 1)
        else if (t.kind === "semi" && brace === 0 && paren === 0 && bracket === 0) {
            return i + 1
        }
        i++
    }
    return tokens.length
}

function parseSingleSpec(
    tokens: Token[],
    startIdx: number,
    kind: "var" | "const" | "type",
    inGroup: boolean,
    hits: string[],
): number {
    let i = startIdx
    if (i >= tokens.length) return i
    if (tokens[i].kind === "semi") return i + 1
    if (inGroup && tokens[i].text === ")") return i

    if (kind === "type") {
        if (tokens[i].kind === "ident" && FORBIDDEN_DECL_NAMES.has(tokens[i].text)) {
            hits.push(`line ${tokens[i].line}: type ${tokens[i].text}`)
        }
        return skipToDeclEnd(tokens, i + 1, inGroup)
    }

    // var / const spec: ident ("," ident)* [Type] ["=" exprList]
    while (i < tokens.length && tokens[i].kind === "ident" && !GO_KEYWORDS.has(tokens[i].text)) {
        if (FORBIDDEN_DECL_NAMES.has(tokens[i].text)) {
            hits.push(`line ${tokens[i].line}: ${kind} ${tokens[i].text}`)
        }
        i++
        if (i < tokens.length && tokens[i].text === ",") {
            i++
            continue
        }
        break
    }
    return skipToDeclEnd(tokens, i, inGroup)
}

function findPackageLevelForbiddenDecls(gnoSource: string): string[] {
    const tokens = tokenizeGno(gnoSource)
    const hits: string[] = []
    let i = 0

    while (i < tokens.length) {
        const tok = tokens[i]
        if (tok.kind === "semi") {
            i++
            continue
        }

        if (tok.kind === "ident" && (tok.text === "var" || tok.text === "const" || tok.text === "type")) {
            const kind = tok.text as "var" | "const" | "type"
            i++
            if (i < tokens.length && tokens[i].text === "(") {
                i++
                while (i < tokens.length && tokens[i].text !== ")") {
                    i = parseSingleSpec(tokens, i, kind, true, hits)
                }
                if (i < tokens.length && tokens[i].text === ")") i++
            } else {
                i = parseSingleSpec(tokens, i, kind, false, hits)
            }
            continue
        }

        if (tok.kind === "ident" && tok.text === "func") {
            i++
            // Receiver method `func (r T) Name(...)` does not create a package-level binding
            if (i < tokens.length && tokens[i].text === "(") {
                i = skipBalanced(tokens, i, "(", ")")
            } else if (i < tokens.length && tokens[i].kind === "ident") {
                if (FORBIDDEN_DECL_NAMES.has(tokens[i].text)) {
                    hits.push(`line ${tokens[i].line}: func ${tokens[i].text}`)
                }
                i++
            }
            // Skip signature + body
            while (i < tokens.length && tokens[i].text !== "{" && tokens[i].kind !== "semi") i++
            if (i < tokens.length && tokens[i].text === "{") {
                i = skipBalanced(tokens, i, "{", "}")
            }
            continue
        }

        // Skip other top-level clauses (`package ...`, `import ...`)
        if (tok.text === "{") {
            i = skipBalanced(tokens, i, "{", "}")
        } else if (tok.text === "(") {
            i = skipBalanced(tokens, i, "(", ")")
        } else {
            i++
        }
    }

    return hits
}

const SAMPLE_ADDR_1 = "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"
const SAMPLE_ADDR_2 = "g1us8428u2a5satrlxzagqqa5m6vmuze025anjlj"

describe("gno v1.9.0 (#6208) generated Gno package-scope builtin/cur guard", () => {
    it("catches grouped, single-line, Unicode, and semicolon-separated package-level decls of cur or builtins", () => {
        const badGno = `package bad
var (
    ok = helper(); cur = 1
    π, len = 0, 2
)
const (
    min = 0
)
func append() {}
`
        expect(findPackageLevelForbiddenDecls(badGno)).toEqual([
            "line 3: var cur",
            "line 4: var len",
            "line 7: const min",
            "line 9: func append",
        ])
    })

    it("does not flag multi-line RHS builtin calls, function-local decls, or receiver methods", () => {
        const okGno = `package good
var (
    ok =
        len("x")
)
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
