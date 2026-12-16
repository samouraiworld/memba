import { keycloakOrigin, withKeycloakOrigin } from '../../../scripts/keycloakCsp.mjs'

const CSP = 'Content-Security-Policy'

/**
 * The header rules with the Keycloak origin of `keycloakUrl` in the site-wide
 * CSP (the `/*` rule). Throws unless exactly one `/*` rule sets a CSP, or when
 * the URL is not https: the build then fails instead of deploying a CSP that
 * blocks sign-in or lets in the wrong host.
 *
 * @param {Array<{ for: string, values?: Record<string, string> }>} headers
 * @param {string | undefined} keycloakUrl
 */
export function applyKeycloakCsp(headers, keycloakUrl) {
    const origin = keycloakOrigin(keycloakUrl, { requireHttps: true })
    let rewritten = 0
    const out = headers.map((rule) => {
        const csp = rule.values?.[CSP]
        if (rule.for !== '/*' || typeof csp !== 'string') return rule
        rewritten++
        return { ...rule, values: { ...rule.values, [CSP]: withKeycloakOrigin(csp, origin) } }
    })
    if (rewritten !== 1) throw new Error(`expected one "/*" header rule with a ${CSP}, found ${rewritten}`)
    return { headers: out, origin }
}
