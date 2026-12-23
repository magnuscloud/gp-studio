import type { MouseEvent } from "react";
import type { Badge, Config, VerificationRun } from "./api";
import { proofRoute } from "./routes";

/** Badge label for a verification level. */
export const badgeLabel = (b?: Badge): string => (b?.level === "ci-cd" ? "CI + CD verified" : b?.level === "ci" ? "CI verified" : "Not yet run");

/** What the badge says: a run that used another language is not shown as this pipeline's own. */
export const badgeState = (b?: Badge): string => (b?.level && b.other_stack ? `Verified with a ${appName(b.other_stack)} app` : badgeLabel(b));
/** "Node.js (npm)" is "Node.js". */
export const appName = (stack: string) => stack.replace(/ \(.*\)$/, "");

/** The badge for a pipeline's settings, as the engine's BadgeFor picks it for the starters. */
export function badgeFor(cfg: Config, runs: VerificationRun[]): Badge {
  const target = cfg.deploy?.target || "none";
  const rank = (r: VerificationRun) => (r.level === "ci-cd" ? 4 : 0) + (r.current ? 2 : 0);
  const best = runs
    .filter((r) => r.ci === cfg.ci?.system && r.target === target && (!r.cloud || r.cloud === cfg.cloud?.provider) && (!r.registry || r.registry === cfg.registry?.type))
    .sort((a, b) => rank(b) - rank(a) || b.date.localeCompare(a.date))[0];
  if (!best) return { level: "", current: false };
  return { level: best.level, current: best.current, run: best, other_stack: best.language && cfg.language?.id && best.language !== cfg.language.id ? best.stack : undefined };
}

/** "docker.io/library/node:24-slim@sha256:0123…" is "library/node:24-slim (build 0123456789ab)". */
const imageBuild = (ref: string) => ref.replace(/^[^/]+\//, "").replace(/@sha256:([0-9a-f]{12})[0-9a-f]*$/, " (build $1)");

/** For the details only, never the badge: the pipeline's files changed after the run. Shown beside the version that ran. */
export function UpdatedNote({ run }: { run: VerificationRun }) {
  return run.current ? null : <>The templates have been updated since this run. The next run will record the new version.</>;
}

/** The base images a run used, without their registry host. */
export const testedImages = (run: VerificationRun): string[] => (run.base_images ?? []).map(imageBuild);

/** Names the base images a still-valid run tested, when newer builds are pinned now. */
export function RefreshedNote({ run }: { run: VerificationRun }) {
  if (!run.current || !run.refreshed?.length) return null;
  return <>Tested with {run.refreshed.map((r) => imageBuild(r.tested)).join(" and ")}. The pipeline now uses a newer build of the same base image{run.refreshed.length > 1 ? "s" : ""}; nothing else changed.</>;
}

export const fmtDate = (d: string) => {
  const t = new Date(`${d}T00:00:00`);
  return isNaN(t.getTime()) ? d : t.toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });
};

/**
 * End-to-end verification badge: whether this kind of pipeline ran green on
 * a real CI system (and cloud). A passing run always reads as verified; the
 * template set, date and images it ran on are details. Hover or
 * focus shows what the run covered, its notes, what it could not cover and
 * where it ran; a click opens the run's proof page (onProof
 * replaces that link, for a page that must not lose its place). Shared by every module's samples: sample says
 * the badge is a Modernize or Migrate run of a sample existing pipeline.
 */
export default function VerifyBadge({ badge, sample, onProof }: { badge?: Badge; sample?: "modernize" | "migrate"; onProof?: (id: string) => void }) {
  const run = badge?.run;
  if (!badge?.level || !run) {
    const what = sample === "modernize" ? "This sample's modernized pipeline has not been run on its CI system yet"
      : sample === "migrate" ? "This sample's pipeline on that CI system has not been run yet"
      : "This CI system and target have not been run end to end yet";
    return <span className="vbadge vb-none" title={what}>Not yet run</span>;
  }
  const cls = badge.level === "ci-cd" && !badge.other_stack ? "vb-cicd" : "vb-ci";
  const gap = run.gaps?.length ? ` · ${run.gaps.length === 1 ? "1 part untested" : `${run.gaps.length} parts untested`}` : "";
  const open = onProof && ((e: MouseEvent) => { e.preventDefault(); onProof(run.id); });
  return (
    <span className={`vbadge vb-open ${cls}`}>
      <a className="vb-link" href={proofRoute(run.id)} onClick={open} aria-label={`${badgeState(badge)}. Open the proof.`}>
        <span aria-hidden="true">✓</span> {badgeState(badge)}
        {gap && <span className="vb-sub">{gap}</span>}
      </a>
      <span className="vb-pop" role="tooltip">
        <b>{badgeLabel(badge)}</b> on template set {run.template_set}, {fmtDate(run.date)}
        {!run.current && <span className="muted"><UpdatedNote run={run} /></span>}
        {run.current && !!run.refreshed?.length && <span className="muted"><RefreshedNote run={run} /></span>}
        {badge.other_stack && <span className="vb-warn">The run used a {appName(badge.other_stack)} app: this CI system and target ran, this language has not yet.</span>}
        <span>{run.tested}.</span>
        {run.notes?.map((n) => <span key={n} className="muted">{n}.</span>)}
        {run.gaps?.map((g) => <span key={g} className="vb-warn">Not covered: {g}.</span>)}
        {run.where && <span className="muted">Ran on {run.where}.</span>}
        <a href={proofRoute(run.id)} onClick={open}>See the proof: screenshots, steps and signature</a>
        <span className="muted small">{sample
          ? `Verified for this sample after ${sample === "modernize" ? "Modernize" : "Migrate"}; your own pipeline may need other changes.`
          : "Verified for this CI system and target; your language and settings may differ from the run's."}</span>
      </span>
    </span>
  );
}

/** Whether this pipeline's CI system and deploy target have run end to end; shown while the person decides. */
export function RouteBadge({ config, runs, onProof }: { config: Config; runs?: VerificationRun[]; onProof: (id: string) => void }) {
  if (!runs?.length || !config.ci?.system) return null;
  return <p className="route-badge"><span className="muted">This CI system and target on real CI:</span> <VerifyBadge badge={badgeFor(config, runs)} onProof={onProof} /></p>;
}
