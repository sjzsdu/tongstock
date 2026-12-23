package f10html

// styleSheet is the look of the document: the tokens of the desktop app
// (its page, its surface, its border, its primary and its texts), so that
// the document looks like the window it is shown in.
//
// The document carries no script: what it does, it does with HTML and CSS.
const styleSheet = `*:root {
  --bg: #0b1220;
  --bg-soft: #0f172a;
  --surface: #111827;
  --surface-2: #151f33;
  --border: #1f2937;
  --border-soft: #182132;
  --primary: #1677ff;
  --primary-soft: rgba(22, 119, 255, 0.14);
  --text: #e2e8f0;
  --muted: #94a3b8;
  --faint: #64748b;
  --up: #f6465d;
  --down: #22c55e;
  --warn: #f59e0b;
  --radius: 12px;
  --mono: ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, monospace;
}

* { box-sizing: border-box; }

html { -webkit-text-size-adjust: 100%; }

body {
  margin: 0;
  background: var(--bg);
  color: var(--text);
  font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB",
    "Microsoft YaHei", "Noto Sans CJK SC", "Source Han Sans SC", sans-serif;
  font-size: 13px;
  line-height: 1.65;
  -webkit-font-smoothing: antialiased;
}

.doc-head {
  position: sticky;
  top: 0;
  z-index: 5;
  background: linear-gradient(180deg, rgba(11, 18, 32, 0.97), rgba(11, 18, 32, 0.9));
  border-bottom: 1px solid var(--border);
  backdrop-filter: saturate(140%) blur(8px);
}

.doc-head-inner {
  max-width: 1120px;
  margin: 0 auto;
  padding: 16px 28px 14px;
}

.doc-kicker {
  font-size: 11px;
  letter-spacing: 0.14em;
  text-transform: uppercase;
  color: var(--primary);
  font-weight: 700;
}

.doc-title {
  margin: 2px 0 4px;
  font-size: 21px;
  font-weight: 700;
  letter-spacing: -0.01em;
}

.doc-meta {
  color: var(--muted);
  font-size: 12px;
}

.doc-body {
  max-width: 1120px;
  margin: 0 auto;
  padding: 20px 28px 56px;
}

.card {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 16px 18px;
  margin-bottom: 16px;
}

.plan {
  border-color: rgba(22, 119, 255, 0.45);
  background: linear-gradient(180deg, var(--primary-soft), transparent 120px), var(--surface);
}

.plan-label {
  font-size: 11px;
  letter-spacing: 0.1em;
  text-transform: uppercase;
  color: var(--faint);
  font-weight: 700;
  margin: 14px 0 8px;
}

.plan-label:first-child { margin-top: 0; }

.plan-summary {
  margin: 0;
  font-size: 14px;
  line-height: 1.75;
}

.plan-empty-title {
  font-weight: 700;
  font-size: 14px;
  margin-bottom: 4px;
}

.plan-empty-text {
  color: var(--muted);
}

.plan-warnings {
  margin: 14px 0 0;
  color: var(--warn);
  font-size: 12px;
}

.plan-highlights {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 6px;
}

.plan-highlights li {
  display: flex;
  gap: 10px;
  align-items: baseline;
  padding: 7px 10px;
  border-radius: 8px;
  background: var(--surface-2);
  border: 1px solid var(--border-soft);
}

.hl-title { color: var(--faint); font-size: 11px; flex: 0 0 auto; }
.hl-label { font-weight: 600; }
.hl-values { margin-left: auto; font-family: var(--mono); color: var(--muted); font-size: 12px; }

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 10px;
}

.kpi {
  background: var(--surface-2);
  border: 1px solid var(--border-soft);
  border-radius: 10px;
  padding: 10px 12px;
  min-width: 0;
}

.kpi-label {
  color: var(--muted);
  font-size: 11px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.kpi-value {
  font-family: var(--mono);
  font-size: 19px;
  font-weight: 600;
  letter-spacing: -0.02em;
  margin-top: 2px;
  word-break: break-all;
}

.kpi-read {
  color: var(--faint);
  font-size: 11px;
  font-family: var(--mono);
}

.chart-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(340px, 1fr));
  gap: 12px;
}

.chart-card {
  background: var(--surface-2);
  border: 1px solid var(--border-soft);
  border-radius: 10px;
  padding: 12px 14px 10px;
  min-width: 0;
}

.chart-title {
  font-weight: 600;
  font-size: 13px;
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 8px;
}

.chart-unit {
  color: var(--faint);
  font-size: 11px;
  font-weight: 400;
  white-space: nowrap;
}

.chart-note {
  color: var(--faint);
  font-size: 11px;
  margin-top: 2px;
}

.chart-card svg { display: block; width: 100%; height: auto; margin-top: 6px; }

.legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  margin-top: 6px;
  color: var(--muted);
  font-size: 11px;
}

.legend span { display: inline-flex; align-items: center; gap: 5px; }

.legend i {
  width: 9px;
  height: 9px;
  border-radius: 3px;
  display: inline-block;
}

.toc {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 4px 0 18px;
}

.toc a {
  color: var(--muted);
  text-decoration: none;
  font-size: 12px;
  padding: 4px 10px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: var(--surface);
  white-space: nowrap;
}

.toc a:hover { color: var(--text); border-color: var(--primary); }

.sec { margin-bottom: 22px; }

.sec-title {
  font-size: 15px;
  font-weight: 700;
  margin: 0 0 2px;
  padding-left: 10px;
  border-left: 3px solid var(--primary);
}

.sec-note {
  color: var(--faint);
  font-size: 11px;
  margin: 0 0 10px 13px;
}

.prose {
  margin: 0 0 10px;
  color: var(--text);
  line-height: 1.8;
}

.table-wrap {
  border: 1px solid var(--border);
  border-radius: 10px;
  overflow: hidden;
  background: var(--surface);
}

table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}

thead th {
  background: var(--bg-soft);
  color: var(--muted);
  font-weight: 600;
  text-align: left;
  padding: 8px 10px;
  border-bottom: 1px solid var(--border);
  white-space: nowrap;
}

tbody td {
  padding: 7px 10px;
  border-bottom: 1px solid var(--border-soft);
  vertical-align: middle;
}

tbody tr:last-child td { border-bottom: none; }

tbody tr:nth-child(even) { background: rgba(148, 163, 184, 0.045); }

tbody tr.picked { background: var(--primary-soft); }

tbody tr.picked td:first-child { box-shadow: inset 3px 0 0 var(--primary); }

td.num, th.num {
  text-align: right;
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

td.label {
  color: var(--text);
  font-weight: 500;
  max-width: 320px;
}

td.label small { color: var(--faint); font-weight: 400; margin-left: 6px; }

.cell {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

.cell .bar {
  position: absolute;
  right: 0;
  top: 3px;
  bottom: 3px;
  border-radius: 4px;
  background: var(--primary-soft);
  z-index: 0;
}

.cell .bar.down { background: rgba(34, 197, 94, 0.14); }

.cell span {
  position: relative;
  z-index: 1;
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
}

.delta {
  font-size: 11px;
  font-family: var(--mono);
  white-space: nowrap;
}

.delta.up { color: var(--up); }
.delta.down { color: var(--down); }
.delta.flat { color: var(--faint); }

.spark {
  display: block;
  width: 74px;
  height: 20px;
  vertical-align: middle;
}

details.more { margin-top: 8px; }

details.more > summary {
  cursor: pointer;
  color: var(--primary);
  font-size: 12px;
  padding: 4px 0;
  list-style: none;
}

details.more > summary::-webkit-details-marker { display: none; }

details.more > summary::before { content: "▸ "; }

details.more[open] > summary::before { content: "▾ "; }

.defs {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
  gap: 0 18px;
}

.defs .row {
  display: flex;
  gap: 12px;
  padding: 7px 0;
  border-bottom: 1px solid var(--border-soft);
  align-items: baseline;
}

.defs .row .k {
  flex: 0 0 38%;
  color: var(--muted);
  font-size: 12px;
}

.defs .row .v {
  flex: 1 1 auto;
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
  word-break: break-word;
}

.defs .row.wide {
  grid-column: 1 / -1;
}

.defs .row .v.text {
  font-family: inherit;
  color: var(--text);
  line-height: 1.75;
}

.doc-foot {
  color: var(--faint);
  font-size: 11px;
  border-top: 1px solid var(--border);
  padding-top: 12px;
  margin-top: 8px;
}

.empty {
  color: var(--faint);
  font-size: 12px;
  padding: 6px 0;
}
`
