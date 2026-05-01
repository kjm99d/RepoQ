# CSS Architecture Decision Record

## Current State

The project uses ~3 000 lines of hand-written CSS split across 7 per-feature sheets:

| File | Purpose |
|------|---------|
| `styles/tokens.css` | Design tokens: color palette, typography, spacing, shadows, z-index, breakpoints |
| `styles/base.css` | Global resets, button/input primitives, layout shells, shared component classes |
| `styles/login.css` | Login page, app shell sidebar, admin group-tree components |
| `styles/qna.css` | Q&A conversation UI, feedback controls, markdown rendering, charts |
| `styles/admin.css` | Admin panel tabs, branch combobox, repo/user access UI |
| `styles/dashboard.css` | Dashboard charts, run detail cards, modal, modern-refresh overrides |
| `styles/responsive.css` | `@media` breakpoint overrides (720 / 940 / 1180 px) |

Naming convention is BEM-like kebab-case (`block-element--modifier`) but not strictly enforced.
Phase 15 standardised the worst offenders (7 classes renamed; see below).
CSS custom properties (`--brand-600`, `--radius-xl`, etc.) serve as the design-token layer.

---

## Why We Don't Use Tailwind Today

**1. Project size is manageable as-is.**
Single product team, ~30 components. The existing 7-file split is already easy to navigate.
A Tailwind migration would touch every component's JSX without delivering new features.

**2. Migration cost outweighs benefit.**
Each component would need a utility-class refactor. Estimated 2–3 weeks of churn for this
codebase with zero user-facing improvement.

**3. Bundle size is acceptable.**
Current CSS output is ~69 KB gzipped — well within the 100 KB budget for a B2B tool.
Tailwind's PurgeCSS pipeline would save ~5–10 KB at the cost of readability and the full migration.

**4. No team familiarity signal.**
No Tailwind patterns appear anywhere in the codebase. Introducing it now would create a
split convention (legacy CSS + utility classes) that is harder to maintain than either alone.

**5. Design token system already exists.**
`tokens.css` provides the same consistency benefit that Tailwind's design-scale provides,
without requiring a framework dependency.

---

## When to Revisit Tailwind (or an Equivalent)

Revisit this decision when **two or more** of the following are true:

- Team grows beyond **3 frontend developers** (convention drift becomes harder to prevent manually)
- Component count crosses **~50** (CSS file size makes discovery harder)
- A **design system overhaul** is triggered for another reason (rebrand, accessibility audit) —
  migration cost is absorbed into the larger effort
- More than **30 % of new CSS** written per sprint is utility-class duplicates (padding, flex,
  gap variants that could be replaced by a single utility token)
- A **component library** is adopted (Radix, shadcn/ui, etc.) that already ships Tailwind config —
  migration cost drops to near zero

---

## Lighter-Weight Alternatives If Pressure Builds

If the above thresholds are not yet met but CSS maintainability is flagged as a problem:

| Option | Cost | Benefit |
|--------|------|---------|
| **PostCSS preset-env + custom utilities** | Low — one config file | Keeps current structure, adds modern CSS nesting/nesting support |
| **CSS Modules per component** | Medium — rename `.css` → `.module.css`, update imports | Compile-time class scoping, eliminates naming collisions without BEM discipline |
| **vanilla-extract / Stitches** | Medium-high — new build step | Typed CSS-in-JS, zero runtime, integrates with existing token system |

---

## Non-Goals (Confirmed Phase 15)

- **No CSS-in-JS framework** adoption planned (runtime overhead not justified for this app's
  interaction complexity)
- **No Tailwind** without a clear team-size or velocity signal (see thresholds above)
- **Full BEM convention NOT enforced** — current consistency-not-strictness approach is kept.
  Phase 15 fixed the 7 worst naming offenders; a wholesale BEM migration is deferred indefinitely
  as low ROI for a codebase this size

---

## Phase 15 BEM Partial Sweep — Classes Renamed

The following 7 classes were renamed to improve BEM consistency.
All CSS definitions and TSX callsites were updated atomically.

| Before | After | Reason |
|--------|-------|--------|
| `team-node-wrap` | `team-node__card` | `wrap` suffix is not a BEM concept; `__card` names the element role |
| `team-node-main` | `team-node__body` | Hyphen-separated child should use `__` separator |
| `team-node-actions` | `team-node__actions` | Hyphen-separated child should use `__` separator |
| `org-action` | `team-node__action-btn` | Loose class disconnected from its block context |
| `tiny-button` | `btn--small` | Standalone utility; `btn` is the block, `--small` is the modifier |
| `answer-feedback-row` | `answer-feedback__row` | Child element should use `__` separator |
| `answer-feedback-note` | `answer-feedback__note` | Child element should use `__` separator |

**Classes kept as-is (and why):**

- `repo-branch-row-trigger` — deeply qualified by context; rename would be cosmetic only
- `qna-scope-summary`, `qna-scope-summary.compact` — `.compact` modifier pattern is intentional
  and consistent across multiple blocks (`language-switcher.compact`, `scope-selector.compact`)
- `check-row` / `repo-check-row` — generic vs prefixed divergence is intentional: `check-row`
  is a reusable pattern, `repo-check-row` extends it in the repo context
- `message-mode-pill`, `message-role` — flat naming is fine; these are leaf elements with
  a single usage site
- `loading-block`, `modal-backdrop`, `modal-panel` — standalone utility blocks; clear enough
  as-is; no BEM parent to attach to

---

*Last updated: phase15. Owner: fe-css-final.*
