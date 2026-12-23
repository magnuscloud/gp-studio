import { useEffect } from "react";
import { BROWSER_EDITION, type Info, type Proof as ProofData, type Repo, type VerificationRun } from "./api";
import { appName, RefreshedNote, UpdatedNote, badgeLabel, fmtDate, testedImages } from "./VerifyBadge";

/** Finds a recorded run by its id: generated pipelines, then the sample pipelines' Modernize and Migrate runs. */
export function findRun(id: string, info?: Info, repos: Repo[] = []): VerificationRun | undefined {
  return info?.runs?.find((r) => r.id === id)
    ?? repos.flatMap((r) => (r.badges ? [r.badges.modernize, ...Object.values(r.badges.migrate ?? {})] : [])).find((b) => b?.run?.id === id)?.run;
}

const took = (s: number) => (s < 60 ? `${s}s` : s < 3600 ? `${Math.floor(s / 60)}m ${s % 60}s` : `${Math.floor(s / 3600)}h ${Math.floor((s % 3600) / 60)}m`);
const utc = (iso: string) => `${fmtDate(iso.slice(0, 10))}, ${iso.slice(11, 16)} UTC`;
const shotUrl = (file: string) => `${BROWSER_EDITION ? "./" : "/"}proof/${file}`;

/**
 * The evidence behind one verified badge (#/proof/<run id>): screenshots of
 * the passing run, its date, version, steps, signature and what each
 * environment answered. Where a screenshot could not be made it says so.
 */
export default function Proof({ id, info, repos, onBack, backLabel }: { id: string; info?: Info; repos: Repo[]; onBack: () => void; backLabel: string }) {
  useEffect(() => { window.scrollTo(0, 0); }, [id]); // braces: scrollTo returns a promise in new browsers
  const run = findRun(id, info, repos);
  const proof: ProofData | undefined = info?.proofs?.find((p) => p.id === id);
  const back = <button className="link back-link" onClick={onBack}>← {backLabel}</button>;
  if (!run) return <>{back}<section><h2>No such run</h2><p>GP Studio has no recorded run called <code>{id}</code>.</p></section></>;

  const title = (section: string, mod?: string) => info?.available?.find((s) => s.section === section)?.modules.find((m) => m.id === mod)?.title ?? mod ?? "";
  const ci = title("ci", run.ci);
  const heading = run.module === "modernize" ? `Modernized sample pipeline on ${ci}`
    : run.module === "migrate" ? `Sample pipeline migrated to ${ci}`
    : run.target && run.target !== "none" ? `${ci} to ${title("deploy", run.target)}` : `${ci}, no deploy`;
  const sample = repos.find((r) => r.id === `demo:${run.sample}`)?.title;
  const runs = proof?.runs ?? [];
  const total = runs.reduce((n, r) => n + (r.seconds ?? 0), 0);
  const images = testedImages(run);
  const sig = proof?.signature;
  const shots = proof?.shots ?? [];

  return (
    <>
      {back}
      <section className="proof">
        <h2>{heading}</h2>
        {sample && <p className="muted proof-sub">{sample}</p>}
        <p className="proof-tested"><span className={`vbadge ${run.level === "ci-cd" ? "vb-cicd" : "vb-ci"}`}>✓ {badgeLabel({ level: run.level, current: run.current })}</span> {run.tested}.</p>
        {!run.current && <p className="muted"><UpdatedNote run={run} /></p>}
        {run.current && !!run.refreshed?.length && <p className="muted"><RefreshedNote run={run} /></p>}
        <dl className="proof-facts">
          <div><dt>Date</dt><dd>{runs[0]?.started ? utc(runs[0].started) : fmtDate(run.date)}</dd></div>
          <div><dt>Template set</dt><dd>{run.template_set}</dd></div>
          {total > 0 && <div><dt>Run time</dt><dd>{took(total)}</dd></div>}
          <div><dt>CI system</dt><dd>{ci}</dd></div>
          {run.cloud && run.target !== "none" && <div><dt>Cloud</dt><dd>{title("cloud", run.cloud)}</dd></div>}
          {run.stack && <div><dt>Test app</dt><dd>{appName(run.stack)}</dd></div>}
          {images.length > 0 && <div><dt>Base images</dt><dd>{images.map((i) => <div key={i}>{i}</div>)}</dd></div>}
        </dl>

        <h3>Screenshots</h3>
        {!proof && <p>No screenshots have been added for this run yet. The facts on this page were recorded when it passed.</p>}
        {shots.map((s) => (
          <figure key={s.file} className="proof-shot">
            <a href={shotUrl(s.file)} target="_blank" rel="noreferrer noopener" title="Open the full-size screenshot"><img src={shotUrl(s.file)} alt={`${s.caption} (${ci})`} /></a>
            <figcaption>{s.caption}</figcaption>
          </figure>
        ))}
        {shots.length > 0 && <p className="muted small">Taken from the CI system's own page after the run. Grey boxes hide the account name. The test project is private.</p>}
        {proof?.missing?.map((m) => <p key={m} className="proof-missing">{m}</p>)}

        {runs.length > 0 && <h3>Steps that ran</h3>}
        <div className="proof-runs">
          {runs.map((r) => (
            <table key={r.title} className="support-table">
              <caption>
                <b>{r.title}</b>{r.number && ` run ${r.number}`}
                {(r.started || r.attempt) && <span className="muted"> · {[r.started && utc(r.started), r.seconds && took(r.seconds), r.attempt && `passed on attempt ${r.attempt}`].filter(Boolean).join(" · ")}</span>}
              </caption>
              <thead><tr><th>Job</th><th>Result</th><th className="num">Time</th></tr></thead>
              <tbody>
                {r.jobs.map((j) => (
                  <tr key={j.name}><td>{j.name}</td><td>{j.skipped ? <span className="muted">Skipped</span> : <span className="ok-text">✓ Passed</span>}</td><td className="num">{j.skipped ? "–" : took(j.seconds ?? 0)}</td></tr>
                ))}
              </tbody>
            </table>
          ))}
        </div>
        {runs.length > 0 && <p className="muted small">Times are each job's own. The CI system's page can show more, because it may add the wait for a runner.</p>}

        {proof && <h3>Signature</h3>}
        {sig ? (
          <dl className="proof-sig">
            <dt>{sig.kind === "image" ? "Image digest" : "Package digest"}</dt><dd>{sig.digest ? <code>{sig.digest}</code> : "Not kept"}</dd>
            <dt>Signed with</dt><dd>{sig.signed_with}</dd>
            <dt>Checked</dt><dd>✓ {sig.verified}</dd>
          </dl>
        ) : proof && <p>This run did not sign anything.</p>}

        {!!proof?.deploys?.length && (
          <>
            <h3>Deployed to</h3>
            <table className="support-table proof-envs">
              <thead><tr><th>Environment</th><th>Smoke test</th></tr></thead>
              <tbody>{proof.deploys.map((d) => <tr key={d.env}><td>{d.env}</td><td>{d.answer ? <span className="ok-text">✓ The app answered {d.answer}</span> : <span className="muted">No smoke test for this target</span>}</td></tr>)}</tbody>
            </table>
          </>
        )}

        {!!run.gaps?.length && <><h3>What this run did not cover</h3><ul>{run.gaps.map((g) => <li key={g}>{g}</li>)}</ul></>}
        {!!run.notes?.length && <><h3>Notes</h3><ul>{run.notes.map((n) => <li key={n}>{n}</li>)}</ul></>}
      </section>
    </>
  );
}
