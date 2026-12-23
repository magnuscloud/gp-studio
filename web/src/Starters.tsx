import type { Sample } from "./api";
import SampleTable, { facetCols, verifyCol, verifyDateCol } from "./SampleTable";

const COLS = [...facetCols<Sample>((s) => s.facets), verifyCol<Sample>((s) => s.badge), verifyDateCol<Sample>((s) => s.badge)];

/**
 * The starter templates on the Generate page, in the shared sample table
 * (filter by CI system, app stack, cloud, target and end-to-end
 * verification; verified first).
 */
export default function Starters({ samples, busy, onSample }: { samples: Sample[]; busy: boolean; onSample: (s: Sample) => void }) {
  const runs = samples.filter((s) => s.badge?.level && s.badge.current);
  const own = runs.filter((s) => !s.badge?.other_stack).length;
  return (
    <section className="starters" id="samples" aria-label="Starter templates">
      <div className="projects-head">
        <h3>Starter templates <span className="muted">({samples.length})</span></h3>
        <span className="muted small">
          Example values; nothing is saved until you press Save. {own} have run on real CI on the same CI system and target, with the same language
          {runs.length > own && <>; {runs.length - own} more with another language</>}. Hover a badge for what the run covered; click it for the proof.
        </span>
      </div>
      <SampleTable label="Starter templates" noun="template" rows={samples} rowKey={(s) => s.id} title={(s) => s.title} about={(s) => s.text}
        cols={COLS} defaultSort="verified" onOpen={onSample} busy={busy}
        actions={(s) => <button onClick={() => onSample(s)} disabled={busy}>Open</button>} />
    </section>
  );
}
