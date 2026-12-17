import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react"
import { formatSend } from "../sign/decode"
import { ACTIVATION_SEND_UGNOT } from "../../lib/activation"
import { loginDomain } from "../../lib/loginChallenge"
// Adena's own app icon, unaltered, from its brand kit (docs.adena.app → Resources → Brand Assets → Download Logo, "app icon").
import adenaLogo from "./adena-logo.svg"
import { shortAddr } from "./format"
import { useDialogKeys } from "./useDialogKeys"
import type { OsSession } from "./useOsSession"
import { walletOnOtherChain } from "./walletLogin"

/** GNOT exactly, never rounded: "0.0024 GNOT". */
const exact = (ugnot: bigint | number) => formatSend(`${ugnot}ugnot`)

/** What Adena shows for the activation, as Adena 1.21.6 renders a bank send (its default message view). */
function AdenaShows() {
    return (
        <>
            <dl className="os-kv os-card" aria-label="Adena should show">
                <dt>Message</dt><dd>1. Transfer</dd>
                <dt>type</dt><dd className="os-mono">/bank.MsgSend</dd>
                <dt>function</dt><dd className="os-mono">Transfer</dd>
                <dt>Memo</dt><dd>Memba Network Activation</dd>
            </dl>
            <p className="os-sub os-flush">Adena does not show a transfer’s recipient or amount: this one is {exact(ACTIVATION_SEND_UGNOT)} to your own address.</p>
        </>
    )
}

export function Head({ title, sub }: { title: string; sub?: string }) {
    return (
        <>
            <h2 className="os-modal-title">{title}</h2>
            {sub && <p className="os-sub os-modal-sub">{sub}</p>}
        </>
    )
}

export function Waiting({ label }: { label: string }) {
    return <div className="os-row" role="status"><span className="os-spin" aria-hidden="true" /><span className="os-sub">{label}</span></div>
}

const reloadTab = () => window.location.reload()

/** While Adena's window is awaited: where it may be after 3 s, and a way out when it never seems to open. */
function AdenaHints({ session }: { session: OsSession }) {
    if (session.noPopup) {
        return <div className="os-note os-warn" role="alert">
            <b>Adena hasn’t answered</b>
            <p className="os-flush">If Adena was updated or reloaded since this tab opened, the tab can’t reach it until it reloads.</p>
            <div className="os-row os-end"><button type="button" className="os-btn" onClick={reloadTab}>Reload tab</button></div>
        </div>
    }
    if (session.slow) {
        return <p className="os-note" role="status">The Adena window may be behind this one or on another screen — click the Adena icon in your toolbar.</p>
    }
    return null
}

/**
 * The connect flow (mockup v4 modalHTML): pick a wallet → Adena not installed
 * / approve in Adena → sign the login message → activate an untransacted
 * address. Every step on the real wallet and login code (useOsSession).
 */
export function ConnectModal({ session }: { session: OsSession }) {
    const { stage, error, note } = session
    const mobileBrowser = /Android|iPhone|iPad|Mobile/i.test(navigator.userAgent)
    const dialog = useRef<HTMLDivElement>(null)
    // The network Adena was on when a switch to Memba's failed: the failure stands while Adena still reports it.
    const [switchFailedOn, setSwitchFailedOn] = useState<string | null>(null)
    const otherChain = stage === "login" ? walletOnOtherChain(session.walletChainId, session.network.chainId) : null
    useEffect(() => {
        if (!stage || !dialog.current) return
        if (dialog.current.contains(document.activeElement)) return
        const first = dialog.current.querySelector<HTMLElement>('button:not(:disabled), a[href]')
        ;(first ?? dialog.current).focus({ preventScroll: true })
    }, [stage])
    const closeable = !!stage && !(stage === "activate" && session.activationForced) && stage !== "activatewait" && stage !== "activatesent"
    useDialogKeys(dialog, !!stage, "button:not(:disabled), a[href], summary", closeable ? session.cancel : undefined)
    if (!stage) return null
    const cost = session.activationCost
    let body: ReactNode
    switch (stage) {
        case "pick":
            body = <>
                <Head title="Connect a wallet" sub="Voting, signing and posting need your approval in the wallet. Memba never holds your keys." />
                <button type="button" className="os-wopt" onClick={session.chooseAdena} autoFocus>
                    <img src={adenaLogo} alt="" width={36} height={36} className="os-wlogo" />
                    <span className="os-grow"><b>Adena</b><span className="os-sub os-block">The gno.land wallet · works with Ledger</span></span>
                </button>
                <div className="os-row os-end"><button type="button" className="os-btn os-quiet" onClick={session.cancel}>Not now</button></div>
            </>
            break
        case "missing":
            body = <>
                <Head title={mobileBrowser ? "Wallet connection needs desktop" : "Adena isn’t installed"}
                    sub={mobileBrowser ? "Adena's mobile wallet is not available yet. You can keep browsing here, then connect from a supported desktop browser." : "Adena is the gno.land wallet. Install it, then come back to this tab."} />
                {!mobileBrowser && <div className="os-card">
                    <ol className="os-steps">
                        <li>Get Adena at <a href="https://www.adena.app" target="_blank" rel="noreferrer">adena.app</a> (Chrome, Edge or Brave)</li>
                        <li>Create or import your account</li>
                        <li>Come back here and press Continue</li>
                    </ol>
                </div>}
                <div className="os-row os-end">
                    <button type="button" className="os-btn os-quiet" onClick={session.cancel}>Not now</button>
                    {!mobileBrowser && <button type="button" className="os-btn" onClick={session.recheck} autoFocus>Continue</button>}
                </div>
            </>
            break
        case "waking":
            body = <>
                <Head title="Opening Adena…" sub="Checking whether Memba is already approved." />
                <Waiting label="Waiting for Adena…" />
                <div className="os-row os-end"><button type="button" className="os-btn os-quiet" onClick={session.cancel}>Cancel</button></div>
            </>
            break
        case "approve":
            body = <>
                <Head title="Approve in Adena" sub="Adena asks whether Memba may see your address. If Adena is locked, it asks for your password first." />
                <Waiting label="Waiting for Adena…" />
                <AdenaHints session={session} />
                <div className="os-row os-end"><button type="button" className="os-btn os-quiet" onClick={session.cancel}>Cancel</button></div>
            </>
            break
        case "login": {
            const chain = session.network.chainId
            const switchWallet = async () => {
                const from = session.walletChainId
                setSwitchFailedOn(null)
                if (!(await session.switchWallet())) setSwitchFailedOn(from)
            }
            body = <>
                <Head title="Sign the login message" sub="It proves you own this address. It’s never sent to the chain and costs nothing." />
                {note && <p className="os-note" role="status">{note}</p>}
                <dl className="os-kv os-card">
                    <dt>Message</dt><dd className="os-mono">Login to {loginDomain()}</dd>
                    <dt>Address</dt><dd className="os-mono">{shortAddr(session.walletAddress)}</dd>
                    <dt>Network</dt><dd>{session.network.chainId}</dd>
                    <dt>Cost</dt><dd>Free</dd>
                </dl>
                {otherChain && <p className="os-note os-err" role="alert">
                    {switchFailedOn === session.walletChainId ? `Adena didn't switch to ${chain}. Switch it to ${chain} in Adena, then sign in.` : otherChain}
                </p>}
                <div className="os-row os-end">
                    <button type="button" className="os-btn os-quiet" onClick={session.cancel}>Cancel</button>
                    {otherChain
                        ? <button type="button" className="os-btn" onClick={() => { void switchWallet() }} autoFocus>Switch Adena to {chain}</button>
                        : <button type="button" className="os-btn" onClick={session.signIn} autoFocus>Sign in Adena</button>}
                </div>
            </>
            break
        }
        case "loginwait":
            body = <>
                <Head title="Confirm in Adena" sub={`Sign the login message only if Adena shows “Login to ${loginDomain()}”, the site in your address bar.`} />
                <Waiting label="Waiting for Adena…" />
                <AdenaHints session={session} />
                <div className="os-row os-end"><button type="button" className="os-btn os-quiet" onClick={session.cancel}>Cancel</button></div>
            </>
            break
        case "activate":
            body = <>
                <Head title="Prepare your wallet to participate" sub="Memba needs to verify that actions come from you. For a wallet that has never sent a transaction on this network, Adena needs this one-time setup before you can sign in." />
                <dl className="os-kv os-card">
                    <dt>Sent to your own address</dt><dd>{exact(ACTIVATION_SEND_UGNOT)} · stays in your wallet</dd>
                    <dt>How often</dt><dd>Once for this address on {session.network.chainId}</dd>
                    <dt>Storage deposit</dt><dd>None · 0 GNOT</dd>
                    <dt>Network fee estimate</dt><dd>{cost ? `${session.activationPriceEstimated ? "about " : ""}${exact(cost.feeUgnot)}` : "reading the network price…"}</dd>
                </dl>
                <p className="os-sub os-flush">Only the network fee is spent. Adena calculates the final fee, which may be lower than this estimate. Check it before you approve.</p>
                <details className="os-card os-adena">
                    <summary>Technical details</summary>
                    <p className="os-sub">This first transaction records your public key so Memba can verify your login signatures. It does not accept a DAO invitation or cast a vote.</p>
                    <AdenaShows />
                </details>
                {session.noFunds && cost && <p className="os-note os-warn" role="status">Activation needs at least {exact(BigInt(cost.feeUgnot) + ACTIVATION_SEND_UGNOT)} here: the network fee and the {exact(ACTIVATION_SEND_UGNOT)} sent to yourself. Send this address at least that much, then activate.</p>}
                {session.balanceUnknown && <p className="os-note os-warn" role="status">{session.balanceError ? "Balance unavailable. Retry the check before activating." : "Checking this address's GNOT balance…"}</p>}
                <div className="os-row os-end">
                    {closeable && <button type="button" className="os-btn os-quiet" onClick={session.cancel}>Later</button>}
                    {session.balanceUnknown && <button type="button" className="os-btn os-quiet" onClick={() => { void session.refreshBalance() }}>Retry balance check</button>}
                    <button type="button" className="os-btn" onClick={session.activate} disabled={session.noFunds || session.balanceUnknown || !cost} autoFocus>Continue in Adena</button>
                </div>
            </>
            break
        case "activatewait":
            body = <><Head title="Confirm in Adena" sub="Approve the activation. Check Adena shows:" /><AdenaShows /><Waiting label="Waiting for Adena…" /></>
            break
        case "activatesent":
            body = <><Head title="Activation sent" sub="The network records your key in its next block, usually within seconds." /><Waiting label="Waiting for the network…" /></>
            break
    }
    const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
        if (e.key === "Escape" && closeable) {
            e.preventDefault()
            session.cancel()
        }
    }
    return (
        <div className="os-scrim os-scrim-center" onClick={(e) => { if (closeable && e.target === e.currentTarget) session.cancel() }}>
            <div ref={dialog} className="os-modal os-glass os-connect-modal" role="dialog" aria-modal="true" aria-label="Connect a wallet" tabIndex={-1}
                onKeyDown={onKeyDown}>
                {body}
                {/* The network note replaces an error from a sign-in it explains. */}
                {error && !otherChain && <p className="os-note os-err" role="alert">{error}</p>}
                {error && !otherChain && session.errorKind === "no-answer" && (
                    <div className="os-row os-end"><button type="button" className="os-btn os-quiet" onClick={reloadTab}>Reload tab</button></div>
                )}
            </div>
        </div>
    )
}
