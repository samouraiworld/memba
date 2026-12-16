import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { COMMITTED_KEYCLOAK_ORIGIN, htmlWithKeycloakOrigin, keycloakOrigin, keycloakOriginFromEnv, withKeycloakOrigin } from './keycloakCsp.mjs'
import { applyKeycloakCsp } from '../netlify/plugins/keycloak-csp/apply.js'

const netlifyToml = readFileSync('../netlify.toml', 'utf8')
const indexHtml = readFileSync('index.html', 'utf8')
const netlifyCsp = netlifyToml.match(/^\s*Content-Security-Policy = "(.*)"$/m)?.[1] ?? ''
const STAGING = 'https://auth.staging.kodera.io'
const env = (url: string | undefined) => ({ VITE_KEYCLOAK_URL: url, VITE_KEYCLOAK_REALM: 'samourai-app', VITE_KEYCLOAK_CLIENT_ID: 'memba-web' })

const directive = (csp: string, name: string) =>
    csp.split(';').map((d) => d.trim().split(/\s+/)).find((d) => d[0] === name)?.slice(1) ?? []

describe('the Keycloak origin of a build', () => {
    it('is the origin of VITE_KEYCLOAK_URL, or none when it is unset or blank', () => {
        expect(keycloakOrigin('https://auth.staging.kodera.io/', { requireHttps: true })).toBe(STAGING)
        expect(keycloakOrigin(' https://auth.kodera.io/realms/x ', { requireHttps: true })).toBe(COMMITTED_KEYCLOAK_ORIGIN)
        expect(keycloakOrigin(undefined, { requireHttps: true })).toBeNull()
        expect(keycloakOrigin('  ', { requireHttps: true })).toBeNull()
    })

    it('refuses http on a deployed build, and anything that is not an http(s) URL', () => {
        expect(() => keycloakOrigin('http://localhost:8080', { requireHttps: true })).toThrow(/https/)
        expect(keycloakOrigin('http://localhost:8080', { requireHttps: false })).toBe('http://localhost:8080')
        expect(() => keycloakOrigin('auth.kodera.io', { requireHttps: false })).toThrow(/not a URL/)
        expect(() => keycloakOrigin("javascript:alert('x')", { requireHttps: false })).toThrow(/https/)
    })

    it('refuses a host that would widen the CSP or leave the meta attribute', () => {
        for (const url of ['https://*', 'https://*.kodera.io', 'https://x;frame-ancestors', "https://x'y", 'https://a"b.com', 'https://a,b', 'https://user:pw@auth.kodera.io']) {
            expect(() => keycloakOrigin(url, { requireHttps: true }), url).toThrow(/plain host/)
        }
        expect(keycloakOrigin('https://auth.staging.kodera.io:8443/auth', { requireHttps: true })).toBe('https://auth.staging.kodera.io:8443')
    })

    it('needs all three settings, or none: one or two of them fail the build', () => {
        expect(keycloakOriginFromEnv(env(STAGING), { requireHttps: true })).toBe(STAGING)
        expect(keycloakOriginFromEnv({}, { requireHttps: true })).toBeNull()
        expect(keycloakOriginFromEnv({ VITE_KEYCLOAK_URL: ' ', VITE_KEYCLOAK_REALM: '' }, { requireHttps: true })).toBeNull()
        expect(() => keycloakOriginFromEnv({ ...env(STAGING), VITE_KEYCLOAK_REALM: ' ' }, { requireHttps: true })).toThrow(/missing: VITE_KEYCLOAK_REALM/)
        expect(() => keycloakOriginFromEnv({ VITE_KEYCLOAK_URL: STAGING }, { requireHttps: true })).toThrow(/missing: VITE_KEYCLOAK_REALM, VITE_KEYCLOAK_CLIENT_ID/)
    })
})

describe('the CSP with the Keycloak origin of the build', () => {
    it('both committed CSPs carry the production origin in connect-src and frame-src', () => {
        expect(netlifyCsp).not.toBe('')
        expect(withKeycloakOrigin(netlifyCsp, COMMITTED_KEYCLOAK_ORIGIN)).toBe(netlifyCsp)
        expect(htmlWithKeycloakOrigin(indexHtml, COMMITTED_KEYCLOAK_ORIGIN)).toBe(indexHtml)
    })

    it('puts the staging origin in place of the production one', () => {
        const csp = withKeycloakOrigin(netlifyCsp, STAGING)
        for (const name of ['connect-src', 'frame-src']) {
            expect(directive(csp, name)).toContain(STAGING)
            expect(directive(csp, name)).not.toContain(COMMITTED_KEYCLOAK_ORIGIN)
        }
        expect(csp.replace(STAGING, COMMITTED_KEYCLOAK_ORIGIN).replace(STAGING, COMMITTED_KEYCLOAK_ORIGIN)).toBe(netlifyCsp)
    })

    it('removes the origin when accounts are off, and keeps everything else', () => {
        const csp = withKeycloakOrigin(netlifyCsp, null)
        expect(csp).not.toContain('auth.kodera.io')
        expect(directive(csp, 'frame-src')).toContain("'self'")
        expect(directive(csp, 'connect-src')).toContain("'self'")
        expect(directive(csp, 'frame-ancestors')).toEqual(["'none'"])
    })

    it('fails when the committed origin is missing from a directive, or found elsewhere', () => {
        expect(() => withKeycloakOrigin("connect-src 'self' https://auth.kodera.io; frame-src 'self'", null)).toThrow(/found it in: connect-src/)
        expect(() => withKeycloakOrigin("connect-src https://auth.kodera.io; frame-src https://auth.kodera.io; script-src https://auth.kodera.io", null)).toThrow(/script-src/)
        expect(() => withKeycloakOrigin("connect-src https://auth.kodera.io.evil.test; frame-src https://auth.kodera.io", null)).toThrow(/found it in: frame-src/)
    })

    it('rewrites the meta policy of index.html, keeping its line breaks', () => {
        const html = htmlWithKeycloakOrigin(indexHtml, STAGING)
        expect(html).toContain(STAGING)
        expect(html.split('\n').length).toBe(indexHtml.split('\n').length)
        expect(html.match(/content-security-policy[^>]*/i)?.[0]).not.toContain(COMMITTED_KEYCLOAK_ORIGIN)
        expect(() => htmlWithKeycloakOrigin('<html></html>', null)).toThrow(/no Content-Security-Policy meta/)
    })
})

describe('the Netlify build plugin', () => {
    const rules = () => [
        { for: '/assets/*', values: { 'Cache-Control': 'immutable' } },
        { for: '/*', values: { 'X-Frame-Options': 'DENY', 'Content-Security-Policy': netlifyCsp } },
    ]

    it('rewrites the site-wide CSP and leaves the other rules alone', () => {
        const { headers, origin } = applyKeycloakCsp(rules(), env(STAGING))
        expect(origin).toBe(STAGING)
        expect(headers[0]).toEqual(rules()[0])
        expect(headers[1].values['X-Frame-Options']).toBe('DENY')
        expect(directive(headers[1].values['Content-Security-Policy'], 'connect-src')).toContain(STAGING)
    })

    it('removes the origin when the deploy has no VITE_KEYCLOAK_URL', () => {
        const { headers, origin } = applyKeycloakCsp(rules(), {})
        expect(origin).toBeNull()
        expect(headers[1].values['Content-Security-Policy']).not.toContain('auth.kodera.io')
    })

    it('fails the build on an http URL or without exactly one site-wide CSP', () => {
        expect(() => applyKeycloakCsp(rules(), env('http://auth.kodera.io'))).toThrow(/https/)
        expect(() => applyKeycloakCsp(rules().slice(0, 1), env(STAGING))).toThrow(/found 0/)
        expect(() => applyKeycloakCsp([...rules(), rules()[1]], env(STAGING))).toThrow(/found 2/)
    })
})
