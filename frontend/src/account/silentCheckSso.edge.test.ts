import { describe, expect, it } from 'vitest'
import handler, { config, SILENT_CHECK_SSO_CSP } from '../../netlify/edge-functions/silent-check-sso'
import { SILENT_CHECK_SSO_PATH } from './loadKeycloak'

const SITE_CSP = "default-src 'self'; frame-src 'self' https://auth.kodera.io; frame-ancestors 'none';"
const page = (status = 200) => new Response('<!doctype html><script src="/silent-check-sso.js"></script>', { status, headers: {
    'content-type': 'text/html', 'x-frame-options': 'DENY', 'content-security-policy': SITE_CSP, 'x-content-type-options': 'nosniff',
} })

describe('the silent sign-in check page headers', () => {
    it('runs on the page keycloak-js frames, and only there', () => {
        expect(config.path).toBe(SILENT_CHECK_SSO_PATH)
    })

    it('lets Memba itself, and only Memba, frame the page', async () => {
        const result = await handler(new Request(`https://memba.club${SILENT_CHECK_SSO_PATH}`), { next: async () => page() })
        expect(result.headers.get('x-frame-options')).toBe('SAMEORIGIN')
        expect(result.headers.get('content-security-policy')).toBe(SILENT_CHECK_SSO_CSP)
        expect(SILENT_CHECK_SSO_CSP).toMatch(/(^|;)\s*frame-ancestors 'self'(;|$)/)
        expect(SILENT_CHECK_SSO_CSP).toMatch(/(^|;)\s*default-src 'none'(;|$)/)
    })

    it('keeps the body, the status and the other headers', async () => {
        const result = await handler(new Request(`https://memba.club${SILENT_CHECK_SSO_PATH}`), { next: async () => page() })
        expect(result.status).toBe(200)
        expect(await result.text()).toContain('/silent-check-sso.js')
        expect(result.headers.get('x-content-type-options')).toBe('nosniff')
        expect(result.headers.get('content-type')).toBe('text/html')
    })
})
