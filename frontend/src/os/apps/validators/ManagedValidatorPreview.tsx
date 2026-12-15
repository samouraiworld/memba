import { useEffect, useId, useRef, useState } from "react"
import { VISIBLE_NETWORKS } from "../../../lib/config"
import { LOCAL_NETWORK_KEY } from "../../../lib/localNetwork"
import { Segmented } from "../../kit/Choice"
import { Toggle } from "../../kit/Toggle"
import { CustomerOperatorConsole, type ActivityEntry } from "./CustomerOperatorConsole"
import "./managedValidatorPreview.css"

// The managed preview offers public networks, with a testnet first for rehearsal.
const networks = Object.entries(VISIBLE_NETWORKS)
    .filter(([key]) => key !== LOCAL_NETWORK_KEY)
    .map(([, network]) => network)
    .sort((a, b) => Number(!!b.isTestnet) - Number(!!a.isTestnet))

const plans = {
    sandbox: { name: "Sandbox", price: 99, topology: "DEV1-S · Testnet sandbox", features: "gno-node-supervisor, gnomonitoring and an automatic spend cap." },
    starter: { name: "Starter Node", price: 129, topology: "PLAY2 · Full / Sentry node", features: "RPC access, snapshots and uptime alerts." },
    managed: { name: "Managed Validator", price: 199, topology: "Dedicated PRO2 · Private VLAN", features: "Isolated gnokms signer with double-sign protection and 24/7 Discord or Telegram alerts." },
    ha: { name: "Managed HA", price: 299, topology: "PRO2-XS validator + dedicated Sentry", features: "Multi-AZ failover readiness and a priority incident SLA." },
    enterprise: { name: "Enterprise / Institutional", price: 449, topology: "Dedicated bare metal / PRO2-M + multi-AZ sentries", features: "Custom SLA, FR/UE DPA and a conditioned key export drill." },
} as const
type Tier = keyof typeof plans
const tiers = Object.keys(plans) as Tier[]
const channels = ["Discord", "Slack", "Telegram", "Email"] as const
const modes = [
    { id: "wizard", name: "Setup Wizard" },
    { id: "console", name: "Customer Console Preview" },
] as const
const upgradePolicies = {
    prepare: { id: "prepare", name: "Prepare-only" },
    automatic: { id: "automatic", name: "Automatic switch" },
    supervised: { id: "supervised", name: "Supervised switch" },
} as const
const upgradeOptions = Object.values(upgradePolicies)
const steps = [
    ["Plan", "Plan & Network"],
    ["Custody", "Custody & Security Architecture"],
    ["Operations", "Monitoring & Operations"],
    ["Dry run", "Dry-Run Summary & Architecture Preview"],
    ["Console", "Customer Operator Console"],
] as const
const managedSigner = "Isolated gnokms Signer"
const ownSigner = "Bring Your Own Remote Signer"
const monikerHint = "Use 1–64 letters or digits. Spaces, dots, hyphens and underscores are allowed between them."

function SwitchRow({ label, detail, checked, onChange }: {
    label: string; detail?: string; checked: boolean; onChange: (value: boolean) => void
}) {
    const id = useId()
    return <div className="mv-switch">
        <div><strong id={id}>{label}</strong>{detail && <small>{detail}</small>}</div>
        <Toggle labelledBy={id} checked={checked} onChange={onChange} />
    </div>
}

function Simulation({ signer, alerts }: { signer: string | null; alerts: boolean }) {
    const stages = ["Private VLAN", signer ?? "Full / Sentry node (unsigned)", "gnoland sync", "gnomonitoring connected"]
    // null is idle. While running, the index is the number of completed stages.
    const [completed, setCompleted] = useState<number | null>(null)
    const length = stages.length
    useEffect(() => {
        if (completed === null || completed === length) return
        const timer = window.setTimeout(() => setCompleted(completed + 1), 650)
        return () => window.clearTimeout(timer)
    }, [completed, length])

    return <section className="mv-simulation" aria-label="Dry-run simulation">
        <strong>Simulated preview — no cloud resources created</strong>
        <ol className="mv-pipeline">
            {stages.map((stage, i) => <li key={stage} data-done={completed !== null && i < completed}>
                <span>{stage}</span>
                <small>{completed !== null && i < completed ? "Simulated" : completed === i ? "Simulating…" : "Pending"}</small>
            </li>)}
        </ol>
        <span role="status">{completed === length ? "Dry run complete." : completed !== null ? `Simulating ${stages[completed]}…` : ""}</span>
        {!alerts && <small>Monitoring is included in the topology. Halt and missed-block alerts are off.</small>}
        <button type="button" className="os-btn" disabled={completed !== null && completed < length} onClick={() => setCompleted(0)}>
            Simulate Dry-Run Provisioning
        </button>
    </section>
}

export default function ManagedValidatorPreview({ onExit }: { onExit: () => void }) {
    const [step, setStep] = useState(0)
    const [mode, setMode] = useState<"wizard" | "console">("wizard")
    const [network, setNetwork] = useState(networks[0])
    const [tier, setTier] = useState<Tier>("managed")
    const [signer, setSigner] = useState(managedSigner)
    const [moniker, setMoniker] = useState("")
    const [contact, setContact] = useState("")
    const [showError, setShowError] = useState(false)
    const [alerts, setAlerts] = useState(true)
    const [upgradePolicy, setUpgradePolicy] = useState<keyof typeof upgradePolicies>("prepare")
    const [routes, setRoutes] = useState<readonly string[]>([])
    const [activity, setActivity] = useState<ActivityEntry[]>([])
    const id = useId()
    const monikerInput = useRef<HTMLInputElement>(null)
    const heading = useRef<HTMLHeadingElement>(null)
    const inConsole = mode === "console"
    const activeStep = inConsole ? steps.length - 1 : step
    const previousStep = useRef(activeStep)
    useEffect(() => {
        if (previousStep.current !== activeStep) heading.current?.focus()
        previousStep.current = activeStep
    }, [activeStep])

    const plan = plans[tier]
    const signs = tier !== "starter"
    const custody = !signs ? "unsigned" : signer === managedSigner ? "managed" : "byo"
    const upgradeName = upgradePolicies[upgradePolicy].name
    const validMoniker = /^[\p{L}\p{N}](?:[\p{L}\p{N} ._-]{0,62}[\p{L}\p{N}])?$/u.test(moniker.trim())
    const error = showError && !validMoniker
    function next() {
        if (step === 1 && !validMoniker) {
            setShowError(true)
            monikerInput.current?.focus()
            return
        }
        setStep(step + 1)
    }
    function reset() {
        setStep(0)
        setMode("wizard")
        setNetwork(networks[0])
        setTier("managed")
        setSigner(managedSigner)
        setMoniker("")
        setContact("")
        setShowError(false)
        setAlerts(true)
        setUpgradePolicy("prepare")
        setRoutes([])
        setActivity([])
    }
    function recordActivity(message: string) {
        const timestamp = new Date().toISOString()
        setActivity(entries => [...entries, { message, timestamp }])
    }

    return <div className="mv-preview">
        <header className="mv-header">
            {!inConsole && <p className="mv-notice">Interactive Product Preview · No payment or cloud provisioning active</p>}
            <div className="mv-title"><h1 tabIndex={-1}>Managed Validator Preview</h1>
                <button type="button" className="os-btn os-quiet" onClick={onExit}>Back to validator monitoring</button>
            </div>
            <div className="mv-mode">
                <Segmented label="Preview mode" options={modes} value={mode} onChange={setMode} />
            </div>
            <ol className="mv-steps" role="list" aria-label="Wizard progress">
                {steps.map(([short], index) => <li key={short} aria-current={index === activeStep ? "step" : undefined} data-reached={index <= step || index === activeStep}>
                    <span>{index + 1}</span> {short}
                </li>)}
            </ol>
        </header>
        {!inConsole && step === 0 && <section className="mv-intro" aria-labelledby={id + "-intro"}>
            <h2 id={id + "-intro"}>Run a Gno validator</h2>
            <p>
                Memba’s turnkey validator runs in the EU on Scaleway fr-par, with automated upgrades via
                gno-node-supervisor, an isolated gnokms signer to prevent double-signing, and 24/7 monitoring and alerts via gnomonitoring.
                Help secure consensus, decentralize the validator set through Proof-of-Contribution, and take part
                in network governance without running infrastructure around the clock.
            </p>
            <ul className="mv-highlights" role="list">
                <li>EU hosting · Scaleway fr-par</li>
                <li>gnokms anti-double-sign</li>
                <li>Automated upgrades &amp; 24/7 alerts</li>
            </ul>
        </section>}
        {inConsole ? <CustomerOperatorConsole heading={heading} title={steps[activeStep][1]} plan={plan}
            chainId={network.chainId} moniker={moniker.trim()} custody={custody} upgradePolicy={upgradeName}
            alerts={alerts} routes={routes} activity={activity} onRecord={recordActivity} />
        : <section className="mv-panel" aria-labelledby={id + "-step"}>
            <h2 id={id + "-step"} ref={heading} tabIndex={-1}>{steps[step][1]}</h2>
            {step === 0 && <>
                <fieldset><legend>Network</legend>
                    <div className="mv-options">{networks.map(value => <label className="mv-choice" key={value.chainId}>
                        <input type="radio" name={id + "-network"} checked={value === network} onChange={() => {
                            setNetwork(value)
                            if (!value.isTestnet && tier === "sandbox") setTier("managed")
                        }} />
                        <span><strong>{value.isTestnet ? "Testnet Sandbox" : "Mainnet"}</strong><small>{value.chainId}</small></span>
                    </label>)}</div>
                    {!network.isTestnet && <p className="mv-caution">Mainnet validators start as candidates. GovDAO onboarding requires a sponsor, and election is not guaranteed.</p>}
                </fieldset>
                <fieldset><legend>B2B plan · Scaleway fr-par</legend>
                    <div className="mv-plans">{tiers.map(key => {
                        const item = plans[key]
                        return <label className="mv-choice mv-plan" key={key}>
                            <input type="radio" name={id + "-plan"} aria-label={item.name} aria-describedby={id + "-" + key}
                                checked={tier === key} disabled={key === "sandbox" && !network.isTestnet}
                                onChange={() => setTier(key)} />
                            <span id={id + "-" + key}><strong>{item.name}</strong>{key === "managed" && <em>Recommended</em>}
                                <b>{item.price} € HT/mois</b><small>{item.topology}</small><small>{item.features}</small>
                            </span>
                        </label>
                    })}</div>
                </fieldset>
            </>}
            {step === 1 && <>
                {signs ? <fieldset><legend>Signing posture</legend><div className="mv-options">
                    {[managedSigner, ownSigner].map(value => <label className="mv-choice" key={value}>
                        <input type="radio" name={id + "-signer"} checked={signer === value} onChange={() => setSigner(value)} />
                        <span><strong>{value}</strong><small>{value === managedSigner ? "Recommended · Anti-double-sign state fencing" : "TMKMS / YubiHSM"}</small></span>
                    </label>)}
                </div></fieldset> : <p>A full or sentry node runs without a consensus signer.</p>}
                <aside className="mv-inset"><h3>Sovereignty &amp; Exit Guarantees</h3>
                    <p>The proposed service runs in Scaleway fr-par (FR/UE). The Memba frontend never takes custody of a seed phrase.</p>
                    <p>The 14-day graceful exit includes an offboarding drill. Encrypted consensus key export requires verified neutralization of the old signer and transfer of its last height, round and step.</p>
                </aside>
                <div className="mv-fields">
                    <label htmlFor={id + "-moniker"}>Validator moniker</label>
                    <input className="os-in" id={id + "-moniker"} ref={monikerInput} value={moniker} maxLength={64} required
                        aria-invalid={error} aria-describedby={id + "-hint"} placeholder="e.g. Paris North"
                        onChange={e => setMoniker(e.target.value)} />
                    <small id={id + "-hint"} className={error ? "mv-error" : undefined}>{error && "Enter a valid moniker. "}{monikerHint}</small>
                    <label htmlFor={id + "-contact"}>Operator contact handle (optional)</label>
                    <input className="os-in" id={id + "-contact"} value={contact} maxLength={80}
                        placeholder="@operator" autoComplete="off" onChange={e => setContact(e.target.value)} />
                </div>
            </>}
            {step === 2 && <>
                <div className="mv-inset">
                    <SwitchRow label="gnomonitoring alerts" detail="Alert on chain halts and missed blocks." checked={alerts} onChange={setAlerts} />
                </div>
                <fieldset><legend>Upgrade policy</legend>
                    <p>Choose how gno-node-supervisor switches binaries at a coordinated halt.</p>
                    <div className="mv-mode"><Segmented label="Upgrade policy" options={upgradeOptions} value={upgradePolicy} onChange={setUpgradePolicy} /></div>
                </fieldset>
                <fieldset><legend>Alert routing preview</legend>
                    <p>Choose sample channels for gnomonitoring.</p>
                    <div className="mv-inset">{channels.map(channel => <SwitchRow key={channel} label={channel} checked={routes.includes(channel)}
                        onChange={enabled => setRoutes(current => enabled ? [...current, channel] : current.filter(item => item !== channel))} />)}</div>
                </fieldset>
            </>}
            {step === 3 && <>
                <div className="mv-summary">
                    <div className="mv-estimate"><div><small>Monthly B2B estimate</small><strong>{plan.price} € HT/mois</strong></div><b>{plan.name}</b></div>
                    <dl>
                        <dt>Topology</dt><dd>Scaleway fr-par · {plan.topology}</dd>
                        <dt>Network</dt><dd>{network.chainId}{!network.isTestnet && signs && " · GovDAO sponsorship and election required"}</dd>
                        <dt>Moniker</dt><dd>{moniker.trim()}</dd>
                        {contact.trim() && <><dt>Operator contact</dt><dd>{contact.trim()}</dd></>}
                        <dt>Consensus signer</dt><dd>{signs ? signer : "None · Full / Sentry node"}</dd>
                        <dt>Alerts</dt><dd>{alerts ? "Halt and missed-block alerts" : "Off"}</dd>
                        <dt>Upgrade watcher</dt><dd>{upgradeName}</dd>
                        <dt>Mock routing</dt><dd>{routes.join(", ") || "None selected"}</dd>
                        <dt>B2B billing entity</dt><dd>Samouraï Coop - Memba<small>Future dedicated Stripe account · Inactive in preview</small></dd>
                    </dl>
                </div>
                <Simulation signer={signs ? signer : null} alerts={alerts} />
            </>}
        </section>}
        {!inConsole && <footer className="mv-footer">
            {step > 0 && <button type="button" className="os-btn os-quiet" onClick={() => setStep(step - 1)}>Back</button>}
            {step === 3 ? <>
                <button type="button" className="os-btn os-ghost" onClick={reset}>Reset preview</button>
                <button type="button" className="os-btn" onClick={() => setMode("console")}>Open Customer Console</button>
            </> : <button type="button" className="os-btn" onClick={next}>Continue</button>}
        </footer>}
    </div>
}
