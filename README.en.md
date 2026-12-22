# StudyBoard · Exam Review Workspace

[简体中文](README.md) · [English](README.en.md)

StudyBoard reads review material and schedules from an Obsidian Vault. Study records stay in Markdown and YAML; the service scans on demand and keeps no database. Layout, theme and settings live only in the current browser. Home, planner, explorer, reading and upload all work without AI.

## First run

1. Unpack the archive into a writable folder. Double-click `StudyBoard.exe`; it creates a `StudyVault` folder next to itself and opens the browser. An existing folder of the same name is read as-is — templates are never written back into it.
2. Open `StudyVault` in Obsidian via "Open folder as vault". Open material on the home page, finish the exercises before expanding the answers, and follow the links inside an answer back to the knowledge point; mastery can also be tapped directly in the web UI.
3. Build your course structure yourself: `Templates/` contains course, chapter, concept, exam and plan templates. Copy them into the `课程/` directory and fill them in.
4. Copy `Templates/考试.md` into the course directory, rename it to `期末考试.md`, and fill in the announced `date`, e.g. `2027-01-08T09:00`. Optionally restrict statistics with `scope: ["一维随机变量", "参数估计"]`; an empty list covers the whole course.
5. Keep the program window open. Stop with Ctrl+C. Starting again reads the same vault. When upgrading, keep the existing StudyVault and back it up regularly.

**Existing vault**　Drop a folder onto the program icon, or run:

```powershell
.\StudyBoard.exe -vault "D:\Notes\ExistingVault"
.\StudyBoard.exe -init -vault "D:\Notes\NewVault" -port 7646
```

With `-vault`, open the URL shown in the console (default [local workspace](http://127.0.0.1:7645)). `-init` only creates a new directory.

## Using the workspace

- Drag desktop tabs to a panel edge to split, onto the tab bar to merge. The explorer and Agent panels keep fixed widths (320/390 px by default, adjustable in Settings); content panels share the remaining space, and drag-splits never squeeze the explorer. The toolbar offers side-by-side reading and a layout reset. Below 720 px width the UI becomes a single-pane mobile layout.
- The explorer is a real nested tree: chapter folders drop their numeric prefixes for display, `_index`/`_course` render as their titles; the course tree starts expanded, while working directories (`Inbox/DDL/规划/Templates`) collapse into a section at the bottom. Concept-note icons are tinted by mastery (red = not learned, amber = acquainted, violet = understood, green = mastered/skilled); hover shows the level. Search by file or path; matching branches expand automatically.
- The planner page opens with a full-month calendar: deadlines colored by state (overdue red, today ringed, exams with their own badge). Click a day to filter the timeline below to it. Home and planner rows open the source note. The page refreshes itself in the background at the configured interval (1 minute by default; returning to the tab refreshes immediately) — no manual refresh anywhere.
- The reading pane has an edit button in the breadcrumb: the editor changes the whole Markdown file, Ctrl+S or "Save" writes it back. If the file changed in Obsidian or elsewhere, saving is refused with a prompt to reopen — other people's edits are never overwritten. Concept notes show a 0–4 mastery stepper in the note header; a click stores and statistics update at once.
- Uploaded, dropped, photographed or pasted files land in `Inbox/YYYY-MM-DD/`. Each upload request is capped at 64 MiB; duplicate names get numeric suffixes. Removing an attachment from a conversation never deletes the original. Uploads never trigger the model.
- The gear in the toolbar opens Settings: theme (system/light/dark), background refresh interval, explorer width, calendar week start, editor font size. Settings and layout live in the current browser.

## Vault protocol

`_course.md` defines a course, `_index.md` a chapter. Child notes inherit course and chapter, or set `course` and `chapter` in frontmatter. Use a unique `name` per course. Concepts (`type: concept`) carry `mastery` 0–4; empty means unassessed. Mastered counts as 3 or 4; the denominator includes unassessed concepts. Plan progress follows checked tasks. Boards never write progress, overdue marks or countdowns back.

- `type: plan`, `daily`, `deadline` and `assignment` notes contribute tasks. Any other note can opt in with `#todo`; `#local` keeps a task out of the boards. Examples live in the vault's 使用指南.
- Date fields: exam `date`, deadline `due`, presentation `present_at`. Date-only means all day; deadlines with a time are measured to the minute. Completion is `status: done`.
- `type: resource` marks reference sheets and self-tests. Templates and Inbox are excluded from statistics by default but remain readable.
- Map new types onto existing views in `protocol.config.yaml` at the Vault root:

```yaml
types:
  lab: {view: deadline, date_field: report_at, collect_tasks: true}
```

## Agent

Click Agent in the toolbar to talk with the study assistant: explanations, problem solving and step checking share one entry, grounded in Vault material with cited sources. Use @ to search chapter folders, notes or files — type `@条件概率#定义` or `@讲义.pdf#2` and pick a match; up to 12 references per turn. Referencing a file inside a course binds the conversation to that course automatically.

Sessions continue per course directory: with a course scope selected, the assistant runs inside that directory and follow-ups continue the same session via `--continue`. Only a new conversation starts a new thread. Refreshing the page clears the on-screen transcript; restarting the server invalidates old session tokens.

| Flag | Behavior |
| --- | --- |
| `-agent herdr` | Default. Requires `hc` on PATH plus at least one declared backend CLI (default `pi`, declared by the `command:` field of the role templates). |
| `-agent off` | Disable model requests; material, upload and mastery editing remain. |
| `-agent-write` | Additionally enable the ingest/curator roles, which run with write-capable tools and may modify files. |

Role templates live in `core/templates/`, embedded at build time. The `command:` field is a registry key, not an arbitrary command line — execution arguments are always constructed server-side. With `-agent-write`, the role dropdown exposes the write roles. Verify answers and citations yourself; state the scope clearly and back up before asking for reorganization.

## Mobile access

Loopback only by default. For a trusted LAN, prepare an HTTPS certificate matching the machine's private IPv4 and trusted by the phone; keep the key outside the Vault. Example:

```powershell
.\StudyBoard.exe -vault ".\StudyVault" -listen <LAN-IP> -cert "<cert-dir>\cert.pem" -key "<cert-dir>\key.pem"
```

Open the HTTPS address shown in the console on the phone.

**Tailscale option**: if every device is on the same tailnet, keep the loopback binding and run `tailscale serve --bg --https=8443 http://127.0.0.1:7645` on the Pi — the workspace becomes reachable at `https://<machine>.ts.net:8443` with automatic HTTPS and device-identity authentication, no certificate management; a dedicated port keeps the main 443 entry free. Username `study`; the password is generated at startup and printed locally. Signed-in users can read the whole visible vault, upload and use the Agent. Personal devices only — never expose the port publicly. Phone and desktop read the same folder; layout and settings stay separate.

## Building from source

Requires Go 1.25+, Node.js 24 and npm. From the project root:

```powershell
npm --prefix web ci
npm --prefix web run build
go test ./...
go build -trimpath -ldflags="-s -w" -o StudyBoard.exe .
```

The Go side stays `gofmt`/`go vet`/`go test` clean. The frontend, PDF support files, vault templates and role templates are embedded into the Go binary; deployment needs neither Node.js nor Go.

## Privacy

`vault-template/课程/` (personal course content) and `StudyVault/` (runtime data) are excluded from version control via `.gitignore`; the repository contains only the implementation and generic templates. Personal study material, verification scripts and build artifacts likewise stay out of version control.
