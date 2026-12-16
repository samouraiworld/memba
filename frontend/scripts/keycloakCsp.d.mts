export declare const COMMITTED_KEYCLOAK_ORIGIN: string
export declare const KEYCLOAK_DIRECTIVES: readonly string[]
export declare function keycloakOrigin(url: string | undefined, options: { requireHttps: boolean }): string | null
export declare function withKeycloakOrigin(csp: string, origin: string | null): string
export declare function htmlWithKeycloakOrigin(html: string, origin: string | null): string
export declare function keycloakOriginFromEnv(env: Record<string, string | undefined>, options: { requireHttps: boolean }): string | null
