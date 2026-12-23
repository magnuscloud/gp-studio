import type { AvailableSection, RoadmapItem, VerificationRun } from "./api";
import VerifyBadge, { appName } from "./VerifyBadge";

interface Props {
  name: string;
  templateSet: string;
  available: AvailableSection[]; // from the template catalog: what this version can generate
  runs: VerificationRun[]; // generated pipelines run end to end
  comingNext: RoadmapItem[]; // from the catalog roadmap: shipped items drop out on their own
}

/** Renders catalog text: `backticks` as code. */
const rich = (text: string) =>
  text.split(/(`[^`]+`)/).map((part, i) => (part.length > 1 && part.startsWith("`") && part.endsWith("`") ? <code key={i}>{part.slice(1, -1)}</code> : part));

/**
 * The Supported tab: what this version supports and what comes next, by the
 * same types (CI systems, languages, clouds, registries, deploy targets).
 * Both tables come from the template catalog, so they never go stale.
 */
export default function Supported({ name, templateSet, available, runs, comingNext }: Props) {
  const types = available.map((s) => ({ section: s.section, title: s.title }));
  const next = (section: string) => comingNext.filter((c) => c.section === section);
  const other = comingNext.filter((c) => !types.some((t) => t.section === c.section));

  const cis = available.find((s) => s.section === "ci")?.modules ?? [];
  const cloudTitle = (id?: string) => available.find((s) => s.section === "cloud")?.modules.find((m) => m.id === id)?.title;
  const of = (target: string, ci?: string) => runs.filter((r) => r.target === target && (!ci || r.ci === ci));
  // Targets that have run come first; the rest keep the catalog's order.
  const targets = [{ id: "none", title: "No deploy (CI only)" }, ...(available.find((s) => s.section === "deploy")?.modules ?? []).filter((m) => m.id !== "none").sort((a, b) => of(b.id).length - of(a.id).length)];
  const apps = [...new Set(runs.map((r) => r.stack).filter(Boolean))].map((s) => appName(s!));

  return (
    <section className="supported" aria-label="Supported">
      <h2>Verified on real CI and clouds</h2>
      <p className="muted intro">
        Every deploy target {name} offers on each CI system, and whether a generated pipeline has run there end to end.
        {apps.length > 0 && <> The runs used {apps.length === 1 ? `a ${apps[0]} app` : `${apps.join(", ")} apps`}.</>} Hover a badge for its date, what ran and what the run did not cover; click it for the proof: screenshots, steps and signature.
      </p>
      <table className="support-table verified-table">
        <thead><tr><th>Deploy target</th>{cis.map((c) => <th key={c.id}>{c.title}</th>)}</tr></thead>
        <tbody>
          {targets.map((t) => (
            <tr key={t.id}>
              <th scope="row">{t.title}</th>
              {cis.map((c) => {
                const cell = of(t.id, c.id);
                return (
                  <td key={c.id}>
                    {cell.length === 0 ? <span className="muted small">Not yet run</span> : cell.map((r) => (
                      <div key={r.id}>
                        <VerifyBadge badge={{ level: r.level, current: r.current, run: r }} />
                        {cell.length > 1 && r.cloud && <span className="muted small"> {cloudTitle(r.cloud) ?? r.cloud}</span>}
                      </div>
                    ))}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>

      <h2 className="next-head">Supported now</h2>
      <p className="muted intro">
        What {name} can generate today (template set {templateSet}). Pick any combination in a project's settings; the form only offers
        what fits together.
      </p>
      <table className="support-table">
        <thead><tr><th>Type</th><th>Supported now</th><th className="num">Count</th></tr></thead>
        <tbody>
          {available.map((s) => (
            <tr key={s.section}>
              <th scope="row">{s.title}</th>
              <td>{s.modules.map((m) => <span key={m.id} className="chip ok" title={m.id}>{m.title}</span>)}</td>
              <td className="num">{s.modules.length}</td>
            </tr>
          ))}
        </tbody>
      </table>

      <h2 className="next-head">Coming next</h2>
      <p className="muted intro">Planned, in order. An item leaves this list when it ships and appears in the table above.</p>
      <table className="support-table">
        <thead><tr><th>Type</th><th>Coming next</th></tr></thead>
        <tbody>
          {types.map((t) => (
            <tr key={t.section}>
              <th scope="row">{t.title}</th>
              <td>
                {next(t.section).length > 0
                  ? next(t.section).map((c, i) => <span key={i} className="chip next">{rich(c.text)}</span>)
                  : <span className="muted">Nothing planned yet</span>}
              </td>
            </tr>
          ))}
          {other.length > 0 && (
            <tr>
              <th scope="row">Other</th>
              <td>{other.map((c, i) => <span key={i} className="chip next">{rich(c.text)}</span>)}</td>
            </tr>
          )}
        </tbody>
      </table>
    </section>
  );
}
