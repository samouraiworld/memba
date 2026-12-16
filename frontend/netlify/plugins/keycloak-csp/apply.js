import { keycloakOriginFromEnv, withKeycloakOrigin } from '../../../scripts/keycloakCsp.mjs'

const CSP = 'Content-Security-Policy'

/**
 * The header rules with the Keycloak origin of the build's environment in the
 * site-wide CSP (the `/*` rule); none unless all three VITE_KEYCLOAK_* are
 * set. Throws unless exactly one `/*` rule sets a CSP, or when the URL is not
 * a plain https origin: the build then fails instead of deploying a CSP that
 * blocks sign-in or lets in the wrong host.
 *
 * @param {Array<{ for: string, values?: Record<string, string> }>} headers
 * @param {Record<string, string | undefined>} env
 */
export function applyKeycloakCsp(headers, env) {
    const origin = keycloakOriginFromEnv(env, { requireHttps: true })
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
