import { useId, type Ref } from "react"

const signerStatus = {
    managed: "gnokms · Anti-Double-Sign Armed",
    byo: "BYO Signer",
    unsigned: "Unsigned Full / Sentry Node",
} as const

export interface ActivityEntry {
    timestamp: string
    message: string
}

interface ConsoleProps {
    heading: Ref<HTMLHeadingElement>
    title: string
    plan: { name: string; price: number; topology: string }
    chainId: string
    moniker: string
    custody: keyof typeof signerStatus
    upgradePolicy: string
    alerts: boolean
    routes: readonly string[]
    activity: readonly ActivityEntry[]
    onRecord: (message: string) => void
}

export function CustomerOperatorConsole({
    heading, title, plan, chainId, moniker, custody, upgradePolicy, alerts, routes, activity, onRecord,
}: ConsoleProps) {
    const id = useId()
    const selectedRoutes = routes.join(", ")
    const routingStatus = selectedRoutes || "No channels selected"
    const testDestination = !alerts ? "alerting is paused" : selectedRoutes || "no channels selected"
    const exportStatus = {
        managed: "Queued for J+14 pending signer neutralization",
        byo: "Consensus key is held by the operator",
        unsigned: "This node has no consensus key",
    }[custody]

    return <section className="mv-console" aria-labelledby={id + "-title"}>
        <p className="mv-console-notice">Simulated Customer Console · Sample Telemetry — No live node, cloud API, or billing active</p>
        <div className="mv-console-identity">
            <div>
                <h2 id={id + "-title"} ref={heading} tabIndex={-1}>{title}</h2>
                <p><strong>{moniker || "Unnamed validator"}</strong> <span>·</span> <code>{chainId}</code></p>
            </div>
            <div className="mv-console-plan">
                <strong>{plan.name}</strong>
                <small>{plan.price} € HT/mois</small>
            </div>
        </div>
        <div className="mv-console-grid">
            <section className="mv-console-card" aria-labelledby={id + "-telemetry"}>
                <h3 id={id + "-telemetry"}>Telemetry &amp; Signer Health</h3>
                <dl className="mv-console-metrics">
                    <div><dt>Uptime</dt><dd>99.98%</dd></div>
                    <div><dt>Missed blocks</dt><dd>{custody === "unsigned" ? "N/A" : "0 / 10,000"}</dd></div>
                    <div><dt>Binary</dt><dd>v1.9.0</dd></div>
                </dl>
                <dl className="mv-console-details">
                    <dt>Signer</dt><dd>{signerStatus[custody]}</dd>
                    <dt>Infrastructure</dt><dd>Scaleway fr-par VLAN + Sentry pool<small>{plan.topology}</small></dd>
                </dl>
            </section>
            <section className="mv-console-card" aria-labelledby={id + "-upgrades"}>
                <div className="mv-console-card-head">
                    <h3 id={id + "-upgrades"}>Automated Upgrade Supervisor</h3>
                    <small>gno-node-supervisor</small>
                </div>
                <dl className="mv-console-details">
                    <dt>Coordinated halt</dt><dd>Ready to stage</dd>
                    <dt>SHA-256 artifact check</dt><dd>Verified</dd>
                    <dt>Upgrade policy</dt><dd>{upgradePolicy}</dd>
                </dl>
                <span className="mv-console-badge">Rollback snapshot ready</span>
            </section>
            <section className="mv-console-card" aria-labelledby={id + "-alerts"}>
                <div className="mv-console-card-head">
                    <h3 id={id + "-alerts"}>Alerting &amp; SLA</h3>
                    <small>gnomonitoring</small>
                </div>
                <dl className="mv-console-details">
                    <dt>{alerts ? "Active channels" : "Selected channels"}</dt><dd>{routingStatus}</dd>
                    <dt>Missed-block rule</dt><dd>{!alerts ? "Paused" : custody === "unsigned" ? "Signer required" : "3 consecutive missed blocks"}</dd>
                    <dt>Halt-countdown rule</dt><dd>{alerts ? "15 minutes before coordinated halt" : "Paused"}</dd>
                    <dt>Sample uptime target</dt><dd>99.9%</dd>
                </dl>
                <button type="button" className="os-btn os-quiet"
                    onClick={() => onRecord(`Simulated test alert logged (${testDestination}).`)}>
                    Send simulated test alert
                </button>
            </section>
            <section className="mv-console-card" aria-labelledby={id + "-operator"}>
                <h3 id={id + "-operator"}>Day-2 Operator Actions</h3>
                <div className="mv-console-actions">
                    <button type="button" className="os-btn os-quiet" onClick={() => onRecord("Dry run · Trigger Snapshot · Snapshot queued")}>Trigger Snapshot</button>
                    <button type="button" className="os-btn os-quiet" onClick={() => onRecord("Dry run · Rotate Sentry Peer · Peer rotation queued")}>Rotate Sentry Peer</button>
                    <button type="button" className="os-btn os-quiet" onClick={() => onRecord(`Dry run · Request Key Export (J+14) · ${exportStatus}`)}>Request Key Export (J+14)</button>
                </div>
                <div className="mv-console-activity">
                    <h4 id={id + "-activity"}>Simulated activity log</h4>
                    <div role="log" aria-labelledby={id + "-activity"}>
                        {activity.length === 0 ? <small>Run an action to see it recorded here.</small>
                            : <ol role="list">
                                {activity.map(({ timestamp, message }, index) => <li key={index}>
                                    <time dateTime={timestamp}>{new Date(timestamp).toLocaleTimeString()}</time>
                                    <span>{message}</span>
                                </li>)}
                            </ol>}
                    </div>
                </div>
            </section>
        </div>
    </section>
}
