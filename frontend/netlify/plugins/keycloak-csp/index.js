/**
 * Local Netlify build plugin: the production CSP in netlify.toml lists the
 * Keycloak origin of this deploy's VITE_KEYCLOAK_URL instead of the committed
 * https://auth.kodera.io, or none when accounts are off (see
 * scripts/keycloakCsp.mjs). Netlify cannot read variables in netlify.toml
 * headers, so a plugin rewrites them before the build.
 */
import { applyKeycloakCsp } from './apply.js'

export const onPreBuild = ({ netlifyConfig, utils }) => {
    try {
        const { headers, origin } = applyKeycloakCsp(netlifyConfig.headers, process.env.VITE_KEYCLOAK_URL)
        netlifyConfig.headers = headers
        console.log(`Keycloak origin in the CSP: ${origin ?? 'none (accounts off)'}`)
    } catch (error) {
        utils.build.failBuild(`keycloak-csp: ${error instanceof Error ? error.message : String(error)}`)
    }
}
