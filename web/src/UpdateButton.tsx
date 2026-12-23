import { useEffect, useRef, useState } from "react";
import { api, type Info, type UpdateStatus } from "./api";

// Remembers the version across the reload that ends an update.
const FROM_KEY = "gpstudio-updated-from";

type State =
  | { at: "closed" } | { at: "checking" } | { at: "updating" } | { at: "restarting" }
  | { at: "found"; status: UpdateStatus } | { at: "done"; from: string } | { at: "failed"; message: string };

/** The top bar's Update button: checks when pressed (never by itself), shows what is new, and installs it when confirmed. */
export default function UpdateButton({ info, unsaved, disabled, onUpdating }: { info: Info; unsaved: boolean; disabled: boolean; onUpdating: (on: boolean) => void }) {
  const [state, setState] = useState<State>(() => {
    const from = sessionStorage.getItem(FROM_KEY);
    sessionStorage.removeItem(FROM_KEY);
    return from && from !== info.version ? { at: "done", from } : { at: "closed" };
  });
  const box = useRef<HTMLDivElement>(null);
  const open = state.at !== "closed";
  const working = state.at === "updating" || state.at === "restarting";
  const failed = (e: any) => setState({ at: "failed", message: String(e?.message ?? e) });

  // Escape or a click elsewhere closes the panel, except during an update.
  useEffect(() => {
    if (!open || working) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") setState({ at: "closed" }); };
    const onDown = (e: MouseEvent) => { if (!box.current?.contains(e.target as Node)) setState({ at: "closed" }); };
    window.addEventListener("keydown", onKey);
    window.addEventListener("mousedown", onDown);
    return () => { window.removeEventListener("keydown", onKey); window.removeEventListener("mousedown", onDown); };
  }, [open, working]);

  const check = () => {
    setState({ at: "checking" });
    // Closed while checking: stay closed.
    api.updateCheck().then((status) => setState((s) => (s.at === "checking" ? { at: "found", status } : s)), (e) => setState((s) => (s.at === "checking" ? { at: "failed", message: String(e?.message ?? e) } : s)));
  };
  const install = async () => {
    setState({ at: "updating" });
    onUpdating(true);
    try {
      await api.updateApply();
      sessionStorage.setItem(FROM_KEY, info.version);
      setState({ at: "restarting" });
    } catch (e) {
      onUpdating(false);
      failed(e);
    }
  };

  const st = state.at === "found" ? state.status : undefined;
  return (
    <div className="update" ref={box}>
      <button className="topbtn" aria-expanded={open} disabled={disabled || working} onClick={() => (open ? setState({ at: "closed" }) : check())} title="Look for a newer version of GP Studio">Update</button>
      {open && (
        <div className="update-panel" role="dialog" aria-label="Update GP Studio">
          <div role="status">
            {state.at === "checking" && <p>Looking for a newer version…</p>}
            {state.at === "updating" && <p><b>Updating…</b> This can take a minute. Keep this tab open.</p>}
            {state.at === "restarting" && <p><b>Updated.</b> Restarting; this tab reloads by itself.</p>}
            {state.at === "done" && <p><b>Updated to v{info.version}</b> (from v{state.from}).</p>}
            {state.at === "failed" && <p className="bad">{state.message}</p>}
            {st && !st.available && <p><b>You have the latest version</b> (v{info.version}).</p>}
            {st?.available && <p><b>{st.latest ? `v${st.latest} is available.` : "A newer version is available."}</b> You have v{info.version}.</p>}
          </div>
          {!!st?.changes?.length && (
            <>
              <h4>What changes</h4>
              <ul className="update-list">
                {st.changes.map((c) => <li key={c.id}>{c.text} <span className="muted small">{c.date}</span></li>)}
                {!!st.more && <li className="muted">and {st.more} more</li>}
              </ul>
            </>
          )}
          {st?.reason && <p>{st.reason}</p>}
          {st?.url?.startsWith("https://") && <p><a href={st.url} target="_blank" rel="noreferrer">Open the release page</a></p>}
          {st?.can_apply && (unsaved
            ? <p className="bad">Save your changes first: the page reloads after the update.</p>
            : <p className="muted small">GP Studio downloads the new version, rebuilds and restarts. Your projects and settings are kept.</p>)}
          {!working && state.at !== "checking" && (
            <div className="actions">
              <button onClick={() => setState({ at: "closed" })}>Close</button>
              {state.at === "failed" && <button onClick={check}>Check again</button>}
              {st?.can_apply && <button className="primary" disabled={unsaved} onClick={install}>Update now</button>}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
