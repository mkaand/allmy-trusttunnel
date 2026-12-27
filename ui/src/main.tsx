import { useEffect, useState, useRef, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import {
  LayoutDashboard,
  MonitorSmartphone,
  History,
  Settings2,
  Info,
  Monitor,
  ShieldCheck,
  Server,
  Eye,
  RefreshCw,
  ChevronRight,
  Plus,
  Search,
  X,
  QrCode,
  Pencil,
  Trash2,
  KeyRound,
  Power,
  Download,
  Copy,
  Smartphone,
  Tablet,
  Laptop,
  Router,
  Box,
  Clock,
  AlertTriangle,
  Check,
  LockKeyhole,
} from "lucide-react";
import "./styles.css";
import "./allmy-theme-controls.css";
import { AllMyThemeControls } from "./AllMyThemeControls";
import { useThemeAdapter } from "./theme";
import { Traffic } from "./Traffic";
type Client = {
  Slug: string;
  Label: string;
  Type: string;
  Notes: string;
  Enabled: boolean;
  Created: number;
  Modified: number;
};
type Snapshot = {
  Revision: string;
  Server: string;
  State: string;
  Transport: string;
  Protocols?: string[];
  Address: string;
  Hostname: string;
  Expires: string;
  Manager: string;
  Zone: string;
  Access: string;
  Clients: Client[];
  Stats: {
    Connections: number | null;
    Received: number | null;
    Sent: number | null;
    Users?: Record<string, {Connections: number | null; Received: number | null; Sent: number | null}>;
    Sampled?: number;
    Epoch?: string;
    Status?: string;
    ClientStatus?: string;
  };
  ReadOnly: boolean;
  Refreshed: number;
  CSRF: string;
  Retention: number;
};
type EventRow = {
  When: number;
  Actor: string;
  Subject: string;
  Action: string;
  Result: string;
};
type Profile = { Config: string; URI: string; PNG: string };
const pages = ["Overview", "Devices", "Activity", "Settings", "About"];
const icons = [LayoutDashboard, MonitorSmartphone, History, Settings2, Info];
const equipment: Record<string, typeof Monitor> = {
  Desktop: Monitor,
  Laptop,
  Phone: Smartphone,
  Tablet,
  Server,
  Router,
  Other: Box,
};
const blank: Client = {
  Slug: "",
  Label: "",
  Type: "Other",
  Notes: "",
  Enabled: true,
  Created: 0,
  Modified: 0,
};
const date = (n: number, zone: string) =>
  n
    ? new Date(n * 1000).toLocaleString("en-GB", {
        timeZone: zone,
        dateStyle: "medium",
        timeStyle: "short",
      })
    : "Unknown";
const failureMessages:Record<string,string> = {
 invalid_input:"Check the submitted fields and password requirements.",
 invalid_username:"Use 1–48 lowercase letters, digits, hyphens, dots or underscores. Start with a letter or digit; consecutive dots are not allowed.",
 duplicate_username:"This username already exists (including disabled clients). Choose a different username.",
 missing_client:"This client is no longer in the registry. Close the dialog and refresh the list.",
 client_limit:"The registry has reached its supported size limit.",
 stale_registry:"The registry changed. Close the dialog and refresh the list before trying again.",
 unsupported_endpoint:"This endpoint version is not supported for client changes.",
 confirmation_required:"Confirm the change before submitting.",
 registry_unavailable:"The Host Bridge could not read the registry. Check the integration.",
 registry_busy:"Another registry transaction is in progress. Refresh the list before retrying.",
 registry_read_only:"Native registry is read-only in the Host Bridge sandbox. Ask the host administrator to apply the registry access policy, then refresh.",
 registry_write_failed:"Registry or journal write failed. Check Host Bridge directory permissions and storage; refresh before retrying.",
 export_rejected:"Endpoint profile validation failed before the live registry was changed. Check the endpoint configuration, certificate and exporter.",
 activation_rolled_back:"VPN activation failed. The bridge restored the previous registry and verified recovery. Refresh the list before retrying.",
 recovery_required:"Registry transaction recovery could not be verified. Do not retry until the Host Bridge has been inspected.",
 change_unconfirmed:"The result of the change could not be confirmed. Refresh the registry before retrying.",
 profile_unavailable:"The endpoint could not generate a verified connection profile.",
 invalid_client_state:"The client is not in the required enabled or disabled state. Refresh the list.",
};
async function api(path: string, body?: object, token?: string) {
  const res = await fetch(
    "/api/" + path,
    body
      ? {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-Console-Nonce": token || "",
          },
          body: JSON.stringify(body),
        }
      : {},
  );
  if (res.status===409 && path==="clients") {
    const payload=await res.json().catch(()=>null);
    const code=payload?.code;
    throw Error(typeof code==="string" && Object.hasOwn(failureMessages,code)?failureMessages[code]:failureMessages.change_unconfirmed);
  }
  if (!res.ok)
    throw Error(
      res.status === 403
        ? "Access denied. Check the trusted sign-in gateway."
        : res.status === 409
          ? "Request rejected. Check the username and refresh the registry."
          : "Cannot reach the console or its host agent. Check the integration settings.",
    );
  return res.json();
}
function Line({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div className="line">
      <span>{name}</span>
      <strong>{children}</strong>
    </div>
  );
}
function Badge({ on, text }: { on: boolean; text?: string }) {
  return (
    <span className={"badge " + (on ? "on" : "")}>
      <i />
      {text || (on ? "Enabled" : "Disabled")}
    </span>
  );
}
function ActivityList({
  zone,
  short = false,
}: {
  zone: string;
  short?: boolean;
}) {
  const [rows, set] = useState<EventRow[]>([]),
    [query, search] = useState(""),
    [page, move] = useState(0),
    [err, error] = useState("");
  useEffect(() => {
    let active = true;
    const id = setTimeout(
      () =>
        api("trail?filter=" + encodeURIComponent(query) + "&page=" + page)
          .then((x) => {
            if (active) {
              set(x);
              error("");
            }
          })
          .catch((e) => {
            if (active) error(e.message);
          }),
      120,
    );
    return () => {
      active = false;
      clearTimeout(id);
    };
  }, [query, page]);
  return (
    <>
      {!short && (
        <div className="controls">
          <Search size={17} />
          <input
            aria-label="Search events"
            placeholder="Search events or actors"
            value={query}
            onChange={(e) => {
              search(e.target.value);
              move(0);
            }}
          />
        </div>
      )}
      {err || (rows.length === 0 && <p>No events to show.</p>)}
      {rows.slice(0, short ? 4 : 30).map((r, i) => (
        <div className="event" key={i}>
          <span className="tile">
            <Clock size={17} />
          </span>
          <div className="grow">
            <b>
              {r.Action === "discover" ? "Discovered" : r.Action} · {r.Subject}
            </b>
            <small>
              {r.Actor} · {r.Result}
            </small>
          </div>
          <small>{date(r.When, zone)}</small>
        </div>
      ))}
      {!short && (
        <div className="buttons">
          <button disabled={!page} onClick={() => move(page - 1)}>
            Previous
          </button>
          <button disabled={rows.length <= 30} onClick={() => move(page + 1)}>
            Next
          </button>
        </div>
      )}
    </>
  );
}
function listenerProtocols(s: Snapshot) {
  const names:Record<string,string>={http1:"HTTP/1.1 over TLS",http2:"HTTP/2 over TLS",http3:"HTTP/3 over QUIC"};
  return s.Protocols?.length?s.Protocols.map(p=>names[p]??p).join(" · "):"Listener configuration unavailable";
}
function Summary({ s, go }: { s: Snapshot; go: (page: string) => void }) {
  const n = s.Clients.length,
    en = s.Clients.filter((d) => d.Enabled).length;
  const healthy = s.State === "active" && !!s.Expires;
  return (
    <>
      <section className="hero">
        <div className="ripple" aria-hidden="true">
          <div>
            <div>
              <div>
                <ShieldCheck size={56} strokeWidth={1.4} />
              </div>
            </div>
          </div>
        </div>
        <div className="intro">
          <div className="overline">
            <i /> TRUSTTUNNEL SERVER
          </div>
          <h2>{healthy ? "Server online" : "Check server"}</h2>
          <p>
            {s.Hostname} <span>·</span>{" "}
            {listenerProtocols(s)} <small>(configured)</small>
          </p>
          <div className="mini">
            <Server size={15} /> TrustTunnel {s.Server}
            <span>/</span>
            <Check size={16} /> Manager online
          </div>
        </div>
      </section>
      <div className="cards">
        {["Registered clients", "Enabled clients", "Disabled clients"].map(
          (name, i) => {
            const Icon = [MonitorSmartphone, ShieldCheck, Power][i];
            return (
              <button
                className="card stat"
                key={name}
                onClick={() => go("Devices")}
              >
                <span className="tile">
                  <Icon size={20} />
                </span>
                <div>
                  <small>{name}</small>
                  <strong>{[n, en, n - en][i]}</strong>
                </div>
                <ChevronRight size={17} />
              </button>
            );
          },
        )}
      </div>
      <div className="overview-stack">
        <Traffic snapshot={s} />
        <section className="card">
          <h3>
            <History />
            Recent activity
            <button className="link" onClick={() => go("Activity")}>
              View all <ChevronRight />
            </button>
          </h3>
          <ActivityList short zone={s.Zone} />
        </section>
      </div>
    </>
  );
}
const names: Record<string, string> = {
  edit: "Edit client",
  create: "Add client",
  disable: "Disable client",
  enable: "Enable client",
  delete: "Delete client",
  rotate: "Rotate password",
  profile: "Connection profile",
};
type DialogState = { op: string; client: Client };
function Dialog({
  s,
  selection,
  close,
  refresh,
}: {
  s: Snapshot;
  selection: DialogState;
  close: () => void;
  refresh: () => void;
}) {
  const { op, client } = selection;
  const [v, set] = useState(client),
    [busy, wait] = useState(false),
    [err, error] = useState(""),
    [profile, show] = useState<Profile>(),
    [copied, mark] = useState(false),
    [password, setPassword] = useState("");
  const modal = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    modal.current?.showModal();
  }, []);
  const editing = op === "edit" || op === "create",
    renaming = op === "edit" && v.Slug !== client.Slug;
  const touches =
    op === "create" ||
    op === "enable" ||
    (client.Enabled && (renaming || (!editing && op !== "profile")));
  const confirm = touches || renaming || op === "delete" || op === "rotate";
  async function submit() {
    if(editing){
      if(!/^[a-z0-9][a-z0-9_.-]{0,47}$/.test(v.Slug)||v.Slug.includes("..")){
        error(failureMessages.invalid_username);return;
      }
      if(s.Clients.some(c=>c.Slug===v.Slug&&(op==="create"||c.Slug!==client.Slug))){
        error(failureMessages.duplicate_username);return;
      }
    }
    wait(true);
    error("");
    try {
      const result = await api(
        "clients",
        {
          Action: op,
          Revision: s.Revision,
          Slug: op === "create" ? v.Slug : client.Slug,
          NewSlug: op === "edit" ? v.Slug : "",
          Label: v.Label,
          Type: v.Type,
          Notes: v.Notes,
          Confirm: true,
          ...(op === "rotate" ? {Password: password} : {}),
        },
        s.CSRF,
      );
      if (op === "profile") {
        show(result);
      } else {
        close();
        refresh();
      }
    } catch (e) {
      error((e as Error).message);
    } finally {
      wait(false);
    }
  }
  return (
    <dialog
      ref={modal}
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) close();
      }}
    >
      <form
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <h3>
          {names[op]}
          <button
            type="button"
            className="link"
            aria-label="Close dialog"
            disabled={busy}
            onClick={close}
          >
            <X />
          </button>
        </h3>
        {editing ? (
          <>
            <label>
              Display name
              <input
                required
                maxLength={96}
                value={v.Label}
                onChange={(e) => set({ ...v, Label: e.target.value })}
              />
            </label>
            <label>
              Username
              <input
                required
                autoCapitalize="none"
                spellCheck={false}
                pattern="[a-z0-9][a-z0-9_.\-]{0,47}"
                maxLength={48}
                value={v.Slug}
                onChange={(e) => set({ ...v, Slug: e.target.value })}
              />
            </label>
            <small>
              Use lowercase letters, digits, hyphens, dots or underscores. Start
              with a letter or digit. Consecutive dots are not allowed.
            </small>
            <label>
              Device type
              <select
                value={v.Type}
                onChange={(e) => set({ ...v, Type: e.target.value })}
              >
                {Object.keys(equipment).map((k) => (
                  <option key={k}>{k}</option>
                ))}
              </select>
            </label>
            <label>
              Notes
              <textarea
                value={v.Notes}
                maxLength={800}
                onChange={(e) => set({ ...v, Notes: e.target.value })}
              />
            </label>
          </>
        ) : (
          <p>
            {client.Label} · {client.Slug}
          </p>
        )}
        {op === "delete" && (
          <p>Deleting this client permanently removes its credentials.</p>
        )}
        {op === "rotate" && (
          <p>
            The old password will stop working. Leave blank to generate a secure password. Import a new profile after rotation.
          </p>
        )}
        {op === "rotate" && <label>New password (optional)<input type="password" autoComplete="new-password" maxLength={256} minLength={12} value={password} onChange={e => setPassword(e.target.value)} /></label>}
        {renaming && (
          <p>
            The password stays the same. Reconfigure the device with its new
            username.
          </p>
        )}
        {touches && (
          <p className="warn">
            <AlertTriangle size={18} />
            This restarts the VPN server and interrupts existing sessions.
          </p>
        )}
        {confirm && (
          <label className="ack" key={v.Slug}>
            <input type="checkbox" required />I understand and confirm this
            change
          </label>
        )}
        {op === "profile" && (
          <p>
            Keep this profile private. Anyone with a copy can sign in as this
            client.
          </p>
        )}
        {profile && (
          <>
            <img
              className="qr"
              src={"data:image/png;base64," + profile.PNG}
              alt="Private import QR code"
            />
            <div className="buttons">
              <button
                type="button"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(profile.URI);
                    mark(true);
                  } catch {
                    error(
                      "Clipboard is unavailable. Use the QR code or configuration file.",
                    );
                  }
                }}
              >
                <Copy />
                {copied ? "Copied" : "Copy import URI"}
              </button>
              <button
                type="button"
                onClick={() => {
                  const a = document.createElement("a");
                  a.href = URL.createObjectURL(
                    new Blob([profile.Config], { type: "application/toml" }),
                  );
                  a.download = client.Slug + ".toml";
                  a.click();
                  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
                }}
              >
                <Download />
                Download configuration
              </button>
            </div>
          </>
        )}
        {err && <p role="alert">{err}</p>}
        {!profile && (
          <div className="buttons">
            <button type="button" disabled={busy} onClick={close}>
              Cancel
            </button>
            <button
              className={op === "delete" ? "danger" : "primary"}
              disabled={busy}
            >
              {busy
                ? "Working…"
                : op === "profile"
                  ? "Show QR code"
                  : op === "edit"
                    ? "Save changes"
                    : names[op]}
            </button>
          </div>
        )}
      </form>
    </dialog>
  );
}
function Devices({ s, refresh }: { s: Snapshot; refresh: () => void }) {
  const [query, search] = useState(""),
    [status, filter] = useState("All"),
    [dialog, select] = useState<DialogState>();
  const clients = s.Clients.filter(
    (x) =>
      (status === "All" || x.Enabled === (status === "Enabled")) &&
      [x.Slug, x.Label, x.Type, x.Notes]
        .join(" ")
        .toLowerCase()
        .includes(query.toLowerCase()),
  );
  return (
    <section className="card">
      <div className="controls">
        <Search size={17} />
        <input
          aria-label="Search clients"
          placeholder="Search devices"
          value={query}
          onChange={(e) => search(e.target.value)}
        />
        <select
          aria-label="Status"
          value={status}
          onChange={(e) => filter(e.target.value)}
        >
          <option>All</option>
          <option>Enabled</option>
          <option>Disabled</option>
        </select>
        <button
          disabled={s.ReadOnly}
          className="primary"
          onClick={() => select({ op: "create", client: blank })}
        >
          <Plus />
          Add client
        </button>
      </div>
      {!clients.length && <p>No matching clients.</p>}
      {clients.map((c) => {
        const Icon = equipment[c.Type] || Box;
        return (
          <article key={c.Slug}>
            <div className="row">
              <span className="tile">
                <Icon />
              </span>
              <div className="grow">
                <b>{c.Label}</b>
                <small>
                  {c.Slug} · {c.Type}
                </small>
              </div>
              <Badge on={c.Enabled} />
              {!s.ReadOnly && (
                <div className="actions">
                  {[
                    "edit",
                    "profile",
                    c.Enabled ? "disable" : "enable",
                    "rotate",
                    "delete",
                  ].map((op, i) => {
                    const Glyph = [Pencil, QrCode, Power, KeyRound, Trash2][i];
                    return (
                      <button
                        key={op}
                        title={names[op]}
                        aria-label={names[op]}
                        disabled={op === "profile" && !c.Enabled}
                        onClick={() => select({ op, client: c })}
                      >
                        <Glyph />
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
            {c.Notes && <p>{c.Notes}</p>}
            <small>
              Created {date(c.Created, s.Zone)} · Modified{" "}
              {date(c.Modified, s.Zone)}
            </small>
          </article>
        );
      })}
      {dialog && (
        <Dialog
          s={s}
          selection={dialog}
          refresh={refresh}
          close={() => select(undefined)}
        />
      )}
    </section>
  );
}
function Settings({ s, refresh }: { s: Snapshot; refresh: () => void }) {
  const [err, error] = useState("");
  return (
    <div className="grid">
      <section className="card">
        <h3>
          <Server />
          Integration
        </h3>
        <Line name="Host agent">Connected</Line>
        <Line name="Endpoint">{s.Address}</Line>
        <Line name="TLS hostname">{s.Hostname}</Line>
        <Line name="Certificate expires">
          {s.Expires
            ? date(Date.parse(s.Expires) / 1000, s.Zone)
            : "Unverified"}
        </Line>
        <Line name="Configured listeners">{listenerProtocols(s)}</Line>
        <Line name="Profile transport">{s.Transport}</Line>
        <Line name="Server">{s.State}</Line>
      </section>
      <section className="card">
        <h3>
          <LockKeyhole />
          Access & history
        </h3>
        <Line name="Access control">
          {s.Access === "closed" ? "Public access closed" : s.Access === "proxy" ? "External gateway" : s.Access}
        </Line>
        <Line name="This session">
          {!s.ReadOnly ? "Administrator" : s.Revision === "" ? "Diagnostic preview" : "Unsupported endpoint version"}
        </Line>
        {s.ReadOnly && <p>{s.Revision === "" ? "This diagnostic preview does not allow changes. Open the configured administration interface to manage clients." : "This endpoint version is not supported for client changes."}</p>}
        <Line name="Time zone">{s.Zone}</Line>
        <label>
          Activity retention
          <select
            disabled={s.ReadOnly}
            value={s.Retention}
            onChange={async (e) => {
              try {
                await api(
                  "clients",
                  {
                    Action: "retention",
                    Revision: s.Revision,
                    Retention: Number(e.target.value),
                  },
                  s.CSRF,
                );
                refresh();
              } catch (e) {
                error((e as Error).message);
              }
            }}
          >
            {[7, 30, 90, 180].map((d) => (
              <option key={d} value={d}>
                {d} days
              </option>
            ))}
          </select>
        </label>
        <p>{err || "Older events are removed automatically."}</p>
      </section>
    </div>
  );
}
function App() {
  const theme = useThemeAdapter();
  const refreshing = useRef(false);
  const route = () =>
    pages.find((p) => p.toLowerCase() === location.hash.slice(1)) || pages[0];
  const [page, set] = useState(route),
    [s, load] = useState<Snapshot>(),
    [err, error] = useState(""),
    [busy, wait] = useState(false);
  const refresh = async () => {
    if (refreshing.current) return;
    refreshing.current = true;
    wait(true);
    try {
      const next: Snapshot = await api("overview");
      load(next);
      error("");
    } catch (e) {
      error((e as Error).message);
      load(undefined);
    } finally {
      refreshing.current = false;
      wait(false);
    }
  };
  const go = (p: string) => {
    location.hash = p.toLowerCase();
  };
  useEffect(() => {
    const navigate = () => {
      set(route());
      scrollTo(0, 0);
    };
    window.addEventListener("hashchange", navigate);
    refresh();
    const poll = window.setInterval(() => { if (!document.hidden && !document.querySelector("dialog[open]")) void refresh(); }, 20000);
    return () => { window.removeEventListener("hashchange", navigate); window.clearInterval(poll); };
  }, []);
  return (
    <>
      <header>
        <div className="wrap">
          <a className="brand" href="#overview">
            <picture><img src={"/logo-" + theme.resolved + ".svg"} alt="AllMy TrustTunnel Manager" /></picture>
          </a>
          <AllMyThemeControls adapter={theme} />
        </div>
      </header>
      <div className="wrap layout">
        <aside>
          <nav>
            {pages.map((p, i) => {
              const Icon = icons[i];
              return (
                <a
                  key={p}
                  href={"#" + p.toLowerCase()}
                  aria-current={page === p ? "page" : undefined}
                >
                  <Icon />
                  {p}
                </a>
              );
            })}
          </nav>
          {s && (
            <div className="side">
              <Badge on text="Agent connected" />
              <small>Manager {s.Manager}</small>
            </div>
          )}
        </aside>
        <main>
          <div className="title">
            <h1>{page}</h1>
            {s?.ReadOnly && (
              <span className="preview">
                <Eye />
                {s.Revision === "" ? "Diagnostic preview" : "Unsupported endpoint"}
              </span>
            )}
            <button aria-label="Refresh" disabled={busy} onClick={refresh}>
              <RefreshCw />
            </button>
          </div>
          {err && <p role="alert">{err}</p>}
          {!s && !err && <p>Checking the host agent…</p>}
          {s && (
            <>
              {page === "Overview" ? (
                <Summary s={s} go={go} />
              ) : page === "Devices" ? (
                <Devices s={s} refresh={refresh} />
              ) : page === "Activity" ? (
                <section className="card">
                  <ActivityList zone={s.Zone} />
                </section>
              ) : page === "Settings" ? (
                <Settings s={s} refresh={refresh} />
              ) : (
                <section className="card about">
                  <img src="/mark.svg" alt="AllMy" />
                  <h2>AllMy TrustTunnel Manager</h2>
                  <p>
                    Independent client management for an existing TrustTunnel
                    endpoint. This project is unaffiliated with the TrustTunnel
                    maintainers.
                  </p>
                  <Line name="Manager">{s.Manager}</Line>
                  <Line name="TrustTunnel">{s.Server}</Line>
                </section>
              )}
              <footer>
                AllMy TrustTunnel Manager {s.Manager}
                <span>Last checked {date(s.Refreshed, s.Zone)}</span>
              </footer>
            </>
          )}
        </main>
      </div>
    </>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
