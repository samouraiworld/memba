/**
 * The silent sign-in check page is the only page Memba may frame, and only
 * from Memba itself: keycloak-js loads it in a hidden iframe on the way back
 * from the sign-in host. Every other page keeps `X-Frame-Options: DENY` and
 * `frame-ancestors 'none'` (netlify.toml). Header rules in netlify.toml cannot
 * make that exception reliably (two rules matching one path may both apply), so
 * this function replaces the two framing headers on this page's response.
 */
interface EdgeContext { next: () => Promise<Response> }

/** The page loads one same-origin script and posts its URL to its parent. */
export const SILENT_CHECK_SSO_CSP = "default-src 'none'; script-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"

export default async function handler(_request: Request, context: EdgeContext): Promise<Response> {
    const response = await context.next()
    const headers = new Headers(response.headers)
    headers.set('X-Frame-Options', 'SAMEORIGIN')
    headers.set('Content-Security-Policy', SILENT_CHECK_SSO_CSP)
    return new Response(response.body, { status: response.status, statusText: response.statusText, headers })
}

export const config = { path: '/silent-check-sso.html' }
