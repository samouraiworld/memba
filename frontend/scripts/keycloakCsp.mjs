/**
 * The Keycloak origin in Memba's two CSPs follows the build's VITE_KEYCLOAK_URL.
 *
 * netlify.toml (production headers) and index.html (the meta policy) are
 * committed with the production origin, https://auth.kodera.io, in connect-src
 * and frame-src. At build time that origin is replaced with the one of
 * VITE_KEYCLOAK_URL (a staging realm, for example), or removed when accounts
 * are off. netlify.toml is rewritten by the local Netlify build plugin
 * (netlify/plugins/keycloak-csp), index.html by vite.config.ts.
 *
 * Plain JavaScript: the Netlify build plugin runs it with Node, without a build step.
 */

/** The origin the committed CSPs carry. */
export const COMMITTED_KEYCLOAK_ORIGIN = 'https://auth.kodera.io'

/** The directives that must list the Keycloak origin: keycloak-js fetches from it and frames it. */
export const KEYCLOAK_DIRECTIVES = ['connect-src', 'frame-src']

/**
 * The origin of a VITE_KEYCLOAK_URL value; null when it is unset or blank
 * (accounts are then off). Throws on a value that is not an http(s) URL, and on
 * an http one when `requireHttps` is set (any deployed build).
 *
 * @param {string | undefined} url
 * @param {{ requireHttps: boolean }} options
 * @returns {string | null}
 */
export function keycloakOrigin(url, { requireHttps }) {
    const value = url?.trim() ?? ''
    if (!value) return null
    let parsed
    try { parsed = new URL(value) } catch { throw new Error(`VITE_KEYCLOAK_URL is not a URL: ${JSON.stringify(value)}`) }
    if (parsed.protocol !== 'https:' && (requireHttps || parsed.protocol !== 'http:')) {
        throw new Error(`VITE_KEYCLOAK_URL must use https${requireHttps ? '' : ' (or http, locally)'}: ${JSON.stringify(value)}`)
    }
    // The URL parser lets `*`, `;`, quotes and commas through in a host: any
    // of them would widen the CSP or break out of index.html's meta.
    if (parsed.username || parsed.password || !/^[a-z0-9.-]+(:\d{1,5})?$/.test(parsed.host)) {
        throw new Error(`VITE_KEYCLOAK_URL must be a plain host name: ${JSON.stringify(value)}`)
    }
    return parsed.origin
}

/**
 * The Keycloak origin of a build's environment: null when none of the URL,
 * the realm and the client id is set (accounts off, as src/lib/config.ts
 * keycloakSettings reads it). Throws when only some of them are set.
 *
 * @param {Record<string, string | undefined>} env
 * @param {{ requireHttps: boolean }} options
 * @returns {string | null}
 */
export function keycloakOriginFromEnv(env, options) {
    const names = ['VITE_KEYCLOAK_URL', 'VITE_KEYCLOAK_REALM', 'VITE_KEYCLOAK_CLIENT_ID']
    const set = names.filter((name) => !!env[name]?.trim())
    if (set.length === 0) return null
    // One or two of the three is a mistake, not a choice: accounts would be
    // off without anyone noticing.
    if (set.length !== names.length) throw new Error(`set all of ${names.join(', ')} or none; missing: ${names.filter((n) => !set.includes(n)).join(', ')}`)
    return keycloakOrigin(env.VITE_KEYCLOAK_URL, options)
}

/**
 * Puts `origin` in place of the committed Keycloak origin in a CSP, or removes
 * the committed origin when `origin` is null. Only connect-src and frame-src
 * change; spacing and line breaks are kept. Throws unless the committed origin
 * appears in exactly those two directives, so a CSP that drifts from this
 * contract fails the build instead of shipping unchanged.
 *
 * @param {string} csp
 * @param {string | null} origin
 * @returns {string}
 */
export function withKeycloakOrigin(csp, origin) {
    const seen = []
    const out = csp.split(';').map((directive) => {
        // Sources and the whitespace between them, kept so line breaks survive.
        const parts = directive.split(/(\s+)/)
        const sources = parts.filter((part) => part !== '' && !/^\s+$/.test(part))
        // Exact source match: a host that merely contains the origin is not it.
        const at = parts.findIndex((part) => part === COMMITTED_KEYCLOAK_ORIGIN)
        if (at === -1) return directive
        seen.push(sources[0])
        if (!KEYCLOAK_DIRECTIVES.includes(sources[0]) || at < 1) return directive
        if (origin) parts[at] = origin
        else parts.splice(at - 1, 2) // the source and the whitespace before it
        return parts.join('')
    }).join(';')
    if (seen.length !== KEYCLOAK_DIRECTIVES.length || !KEYCLOAK_DIRECTIVES.every((name) => seen.includes(name))) {
        throw new Error(`the CSP must list ${COMMITTED_KEYCLOAK_ORIGIN} in ${KEYCLOAK_DIRECTIVES.join(' and ')} only; found it in: ${seen.join(', ') || 'none'}`)
    }
    return out
}

/** index.html's CSP meta (not the comment above it): its content attribute. */
const CSP_META = /(<meta\s+http-equiv="Content-Security-Policy"\s+content=")([^"]*)(")/

/**
 * index.html with the Keycloak origin of the build in its CSP meta.
 *
 * @param {string} html
 * @param {string | null} origin
 * @returns {string}
 */
export function htmlWithKeycloakOrigin(html, origin) {
    if (!CSP_META.test(html)) throw new Error('index.html has no Content-Security-Policy meta')
    return html.replace(CSP_META, (_, head, csp, tail) => `${head}${withKeycloakOrigin(csp, origin)}${tail}`)
}
