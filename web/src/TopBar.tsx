import { useState } from "react";
import { api, BROWSER_EDITION, type Info } from "./api";
import { isList, type Page, type View } from "./routes";
import UpdateButton from "./UpdateButton";
import Wordmark from "./Wordmark";

/** The bar along the top: brand and version, main navigation, the open project, the output folder, Update and Quit. */
export default function TopBar(props: {
  info?: Info; view: View; routed: boolean; inProject: boolean; title: string; dir?: string; unsaved: boolean; onError: (message: string) => void;
  goHome: () => void; setView: (v: View) => void; leaveTo: (to: Page) => void; goGuide: () => void;
}) {
  const { info, view, routed, inProject, title, dir, unsaved, onError, goHome, setView, leaveTo, goGuide } = props;
  const [updating, setUpdating] = useState(false);
  const [quitting, setQuitting] = useState(false);
  const quit = () => {
    if (unsaved && !window.confirm("You have unsaved changes. Quit GP Studio and discard them?")) return;
    setQuitting(true);
    api.quit().catch((e) => { setQuitting(false); onError(`Could not quit: ${e?.message ?? e}`); });
  };
  return (
    <header className="top">
        <div className="brand-block">
          <button className="brand" onClick={goHome} title="Back to the start page"><Wordmark name={info?.name ?? "GP Studio"} /></button>
          {info && <span className="ver" title={`Templates ${info.template_set}${info.commit ? ` · commit ${info.commit}` : ""}`}>v{info.version}</span>}
        </div>
        {info?.tagline && <span className="tagline">{info.tagline}</span>}
        <nav className="gnav" aria-label="Main">
          <button disabled={!routed} className={view === "home" || isList(view) || view === "assess" || view === "modernize" || view === "migrate" || view === "proof" || inProject ? "cur" : ""} onClick={() => (inProject ? goHome() : setView("home"))} aria-current={view === "home" || isList(view) || view === "assess" || view === "modernize" || view === "migrate" || view === "proof" || inProject ? "page" : undefined}>Home</button>
          <button disabled={!routed} className={view === "supported" ? "cur" : ""} onClick={() => (inProject ? leaveTo("supported") : setView("supported"))} aria-current={view === "supported" ? "page" : undefined}>Supported</button>
          <button disabled={!routed} className={view === "prefs" ? "cur" : ""} onClick={() => (inProject ? leaveTo("prefs") : setView("prefs"))} aria-current={view === "prefs" ? "page" : undefined}>Settings</button>
          <button disabled={!routed} className={view === "guide" ? "cur" : ""} onClick={() => (inProject ? goGuide() : setView("guide"))} aria-current={view === "guide" ? "page" : undefined}>Guide</button>
        </nav>
        {inProject && <span className="crumb">› {title}</span>}
        <span className="grow" />
        {BROWSER_EDITION ? <div className="repo">Browser edition: files are downloaded as a ZIP</div> : <div className="repo" title={dir}>Output: <code>{dir}{info?.per_project ? "/<project>" : ""}</code></div>}
        <div className="local" title={info?.privacy}>🔒 {BROWSER_EDITION ? "Runs in this tab" : "Local only"} · no telemetry</div>
        {info?.updates && <UpdateButton info={info} unsaved={unsaved} disabled={quitting} onUpdating={setUpdating} />}
        {!BROWSER_EDITION && <button className="topbtn" onClick={quit} disabled={updating || quitting} title="Stop GP Studio">{quitting ? "Stopping…" : "Quit"}</button>}
      </header>
  );
}
