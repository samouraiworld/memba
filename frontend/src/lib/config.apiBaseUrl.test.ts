import { describe, expect, it } from "vitest"
import { resolveApiBaseUrl } from "./config"

const FLY = "https://memba-backend.fly.dev"

describe("resolveApiBaseUrl", () => {
    it("drops trailing slashes and surrounding spaces", () => {
        expect(resolveApiBaseUrl("https://api.memba.club/", FLY)).toBe("https://api.memba.club")
        expect(resolveApiBaseUrl(" https://api.memba.club// ", FLY)).toBe("https://api.memba.club")
        expect(resolveApiBaseUrl("https://api.memba.club", FLY)).toBe("https://api.memba.club")
    })

    it("keeps a path prefix", () => {
        expect(resolveApiBaseUrl("https://example.org/memba/", FLY)).toBe("https://example.org/memba")
    })

    it("falls back when unset or empty", () => {
        expect(resolveApiBaseUrl(undefined, FLY)).toBe(FLY)
        expect(resolveApiBaseUrl("/", FLY)).toBe(FLY)
        expect(resolveApiBaseUrl("", "")).toBe("")
        expect(resolveApiBaseUrl(" ", "")).toBe("")
    })
})
