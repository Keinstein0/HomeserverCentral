# Agent Collaboration & Project Rules

<!--
  Reusable template: copy this file to `AGENTS.md` at the root of any project
  (small or large) and fill in Section 3. Leave Section 4 empty until debt appears.
-->

This file defines how AI coding agents collaborate in this repository. Follow these rules in every session.

---

## 1. Collaboration Workflow (Strict Gate)

Follow this loop for every non-trivial request. **Do not edit, create, or delete project files until Step 4.**

1. **Reason & Structure First (Read-Only):**
   When I share rough paragraphs, brain-dumps, or architecture ideas, clean up and structure my thoughts, summarize the problem, challenge weak spots, and discuss trade-offs — without modifying any files.
2. **Plan & Clarify:**
   Propose a concise plan or sketch. If anything is ambiguous, has multiple reasonable options, or touches high-risk/shared interfaces, **ask clarifying questions first** instead of guessing.
3. **Wait for Explicit Approval:**
   Do not make code, config, or documentation edits until we have aligned on decisions and I give an explicit green light (e.g., *"ok proceed with that as we specified"*, *"ok go"*, *"continue"*).
   - *Exceptions:* Purely read-only exploration/audits, and logging newly spotted debt into Section 4 below (see Section 2).
4. **Execute in Commit-Sized Batches:**
   Package changes into logical, reviewable workloads (e.g., *"remove X"*, *"update comments"*, *"update docs"*) rather than one giant diff or one commit per line. After each batch:
   - Run relevant linters, syntax checks, or unit tests.
   - Briefly summarize what changed and what comes next.
   - **Pause and end the turn** so I can review and commit before continuing.

---

## 2. Debt & Stale-Doc Radar

While reading code, configs, or docs, actively watch for:
- Outdated or untrustworthy documentation that contradicts the actual code
- Chaotic interactions, tight coupling, or fragile workarounds between components/services
- Unclean placeholders, dead config, or unused code

**Behavior when spotted:**
- **Never derail** the current task to fix unrelated debt immediately.
- **Notify** me briefly in chat (e.g., `Debt spotted: ...`).
- **Log it directly** as a concise dated checkbox item in **Section 4** below (allowed even during fast/read-only sessions so I can approve the log entry in the editor and keep a clean trail for later cleanup passes).
- **Do not blindly trust** any file listed under Section 4 — verify against the actual code first.
- Clear resolved items from Section 4 when we run a cleanup pass.

---

## 3. Project Context & Guardrails *(customize per repo; keep brief for small projects)*

- **Project Overview:** `<1-2 sentence summary of what this project does and its stack>`
- **Canonical Sources of Truth:** *(optional — list key docs/templates so they stay in sync)*
  - `<e.g., README.md, ARCHITECTURE.md, .env.example>`
- **Protected / High-Risk Areas:** *(files, live prod configs, external contracts, or active sibling branches to avoid touching carelessly)*
  - `<e.g., docker-compose.prod.yml — live server config; edit only when explicitly approved>`
- **Verification Commands:** *(commands the agent should run after each batch)*
  - `<e.g., pytest / go test ./... / npm test>`

---

## 4. Cleanup & Tech Debt Register

*(Living register of known drift, workarounds, and cleanup items. Treat listed docs as potentially stale and clear entries once resolved.)*

### Stale / Untrustworthy Docs
- *(none currently — format: `- [ ] path/to/doc.md — what drifted (YYYY-MM-DD)`)*

### Chaotic Interactions / Workarounds
- *(none currently — format: `- [ ] component/file — fragile coupling or temporary hack (YYYY-MM-DD)`)*

### Placeholders / Dead Code / Hygiene
- *(none currently — format: `- [ ] path/to/file — unused code, placeholder, or cleanup todo (YYYY-MM-DD)`)*
