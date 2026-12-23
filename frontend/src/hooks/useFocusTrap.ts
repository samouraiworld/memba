import { useEffect, useLayoutEffect, useRef, type RefObject } from "react"

const FOCUSABLE =
    'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

function getFocusable(container: HTMLElement): HTMLElement[] {
    return Array.from(container.querySelectorAll<HTMLElement>(FOCUSABLE))
        .filter(el => el.offsetParent !== null)
}

export interface FocusTrapOptions {
    /** Whether the trap gives the focus back to the element focused before
     *  it, when it ends. Read when the trap ends (default true). A trap in a
     *  Memba OS window passes whether that window is still the active one:
     *  focusing an element in a background window would raise that window. */
    restoreFocus?: boolean
}

export function useFocusTrap(
    ref: RefObject<HTMLElement | null>,
    active: boolean,
    options?: FocusTrapOptions,
): void {
    // The latest committed value, read by the cleanup below without making
    // the trap restart when it changes. A layout effect runs before the
    // passive cleanup of the same commit, so a render that ends the trap and
    // changes restoreFocus is read with its new value.
    const restoreFocus = useRef(options?.restoreFocus ?? true)
    useLayoutEffect(() => {
        restoreFocus.current = options?.restoreFocus ?? true
    })

    useEffect(() => {
        if (!active || !ref.current) return

        const container = ref.current
        const previousFocus = document.activeElement as HTMLElement | null

        const focusable = getFocusable(container)
        if (focusable.length > 0) focusable[0].focus()

        function handleKeyDown(e: KeyboardEvent) {
            if (e.key !== "Tab") return
            const els = getFocusable(container)
            if (els.length === 0) return
            const first = els[0]
            const last = els[els.length - 1]
            if (e.shiftKey && document.activeElement === first) {
                e.preventDefault()
                last.focus()
            } else if (!e.shiftKey && document.activeElement === last) {
                e.preventDefault()
                first.focus()
            }
        }

        container.addEventListener("keydown", handleKeyDown)

        return () => {
            container.removeEventListener("keydown", handleKeyDown)
            if (restoreFocus.current) previousFocus?.focus()
        }
    }, [ref, active])
}
