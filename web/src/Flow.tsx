import { useState } from "react";
import type { FlowStep, ModuleFlow } from "./api";
import { rich } from "./About";

const WHERE: Record<FlowStep["where"], string> = { you: "You", tool: "GP Studio, on this machine", repo: "Your repository", ci: "Your CI system" };

interface Group { where: FlowStep["where"]; steps: { step: FlowStep; n: number }[] }

/** Neighbouring steps by the same actor share one boundary. */
function groups(steps: FlowStep[]): Group[] {
  const out: Group[] = [];
  steps.forEach((step, i) => {
    const last = out[out.length - 1];
    if (last?.where === step.where) last.steps.push({ step, n: i + 1 });
    else out.push({ where: step.where, steps: [{ step, n: i + 1 }] });
  });
  return out;
}

/**
 * One track of boxes. With onSelect the boxes are buttons that open their
 * detail under the track; without it every box shows its detail itself.
 */
function Track({ label, steps, ordered = true, selected, onSelect }: { label: string; steps: FlowStep[]; ordered?: boolean; selected?: number; onSelect?: (n: number) => void }) {
  return (
    <div className={`flow-track ${ordered ? "ordered" : ""} ${onSelect ? "" : "full"}`} role="group" aria-label={label}>
      {groups(steps).map((g) => (
        <div key={g.steps[0].n} className={`flow-zone fz-${g.where}`} style={{ flexGrow: g.steps.length }}>
          <span className="flow-where" title={WHERE[g.where]}>{WHERE[g.where]}</span>
          <div className="flow-boxes">
            {g.steps.map(({ step, n }) => {
              const body = <>
                <b>{ordered && <span className="flow-n">{n}</span>}{step.title}</b>
                <span className="flow-short">{step.short}</span>
              </>;
              return onSelect
                ? <button key={n} className={`flow-box ${selected === n ? "sel" : ""}`} aria-expanded={selected === n} onClick={() => onSelect(n)}>{body}</button>
                : <div key={n} className="flow-box">{body}<span className="flow-text">{rich(step.text)}</span></div>;
            })}
          </div>
        </div>
      ))}
    </div>
  );
}

/**
 * How a module works, at the top of its page (text from the catalog's
 * flows.yaml). One row by default, so the starters and samples below stay in
 * view; a box opens its detail, and "Show the full flow" opens everything.
 */
export default function Flow({ flow }: { flow?: ModuleFlow }) {
  const [full, setFull] = useState(false);
  const [selected, setSelected] = useState<number>();
  if (!flow) return null;
  const step = selected ? flow.steps[selected - 1] : undefined;
  return (
    <section className="flow" aria-label={flow.title}>
      <div className="flow-head">
        <h3>{flow.title}</h3>
        {!full && <span className="muted small">Click a step for details.</span>}
        <button className="link" aria-expanded={full} onClick={() => { setFull(!full); setSelected(undefined); }}>{full ? "Show less" : "Show the full flow"}</button>
      </div>
      {full ? <Track label="Steps" steps={flow.steps} /> : <Track label="Steps" steps={flow.steps} selected={selected} onSelect={(n) => setSelected(n === selected ? undefined : n)} />}
      {step && <p className="flow-detail" role="status"><b>{selected}. {step.title}.</b> {rich(step.text)}</p>}
      {full && (
        <>
          <h4>{flow.after.title}</h4>
          <p className="muted small">{rich(flow.after.note)}</p>
          <Track label={flow.after.title} steps={flow.after.steps} ordered={flow.after.ordered !== false} />
          <dl className="flow-facts">
            <div><dt>Reads</dt><dd>{rich(flow.reads)}</dd></div>
            <div><dt>Writes</dt><dd>{rich(flow.writes)}</dd></div>
            <div><dt>Never</dt><dd>{rich(flow.never)}</dd></div>
          </dl>
        </>
      )}
    </section>
  );
}
