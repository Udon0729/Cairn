# Cairn workspace guide

[Setup](../README.md#set-up-a-new-host) · [Research exploration](../cairn-local/exploration.md) · [Experiment notebook](../cairn-local/experiments.md) · [Operations](operations.md)

## Write and review

Open `https://<MagicDNS-hostname>:8446/papers/` on a device signed in to the same Tailscale account as the host. On iPhone and iPad, use **Share → Add to Home Screen** in Safari. The app requires a network connection. The dashboard uses Japanese labels.

The **原稿** list links directly to the editor and the latest PDF. Visible rows preview the first page of the last successful build. The host renders a small PNG in the offline PDF container on first use, then keeps up to 64 previews in memory by PDF version. PDF.js is the fallback. The private API, previews and PDFs use `no-store`. Use **コンパクト表示** beside the refresh button for a shorter list without previews. The browser remembers this preference on each device. On wider screens, the full list also links to references, experiments, claims, PDF history and SyncTeX when available.

Select a title to open manuscript tools and settings side by side. On phones, switch between **原稿の操作** and **原稿設定** in the same dialog. Use the bottom bar to move between the six main sections. Expand **文献を追加** in the library or **実験の操作・関連原稿** in the experiment notebook for more controls.

1. Choose **新規原稿**. Start with a Japanese LuaLaTeX template or an English pdfLaTeX template, or import a trusted ZIP. Select **編集** to open the Overleaf editor. The **Overleaf CE** link opens the full CE project list.
2. Select a project name or its **…** menu to manage its status, deadline, tags, notes, and optional Overleaf Cloud link. Saving the link only creates a bookmark. Choose **Git 接続を確認** to check read access to that project using the personal Git token on NixOS. The check leaves both manuscripts intact. Open **Git 双方向同期** for [reviewed two-way Git sync](../cairn-local/git-sync.md). Each project has its own explicit file selection and approval. Pulls create a verified new manuscript. Pushes require review and a separate confirmation for every deletion.
3. Choose **PDF を生成** on the dashboard to update the page count, TODO count, and citation and typesetting warnings. The editor updates its own preview independently. A failed build leaves the last successful PDF available. Only errors expand automatically. Review items, minor overflow (up to 1 pt) and font information start collapsed. Duplicate messages show their count. These display categories do not change submission rules.
4. Choose **今すぐ保存** to capture the source and attachments in a ZIP. Cairn also checks for changes on startup and every 30 minutes. Restoring a snapshot creates a separate project. ZIPs exclude CE history, comments, compiler settings, and dashboard notes. Check the main file and compiler after restoring.

## Browse and compare PDF versions

Select a project, generate a PDF from the dashboard, then open **PDF 履歴・比較** under **執筆・資料**. Cairn saves one version per successful dashboard build. Editor previews and scheduled source backups do not create PDF versions. Source snapshots remain available separately as ZIP files.

- Use the version menus to select builds of the same project by number and timestamp. The download icons save the original PDFs.
- Use **単独** to read any saved version. Use **左右比較** to see the older version on the left and the newer version on the right.
- **差分** overlays both pages. Red marks ink in the older version, teal marks ink in the newer version, and gray marks shared content. The viewer compares rendered pixels at matching page numbers. Reflow can highlight an entire paragraph, and inserting a page can shift all subsequent comparisons.
- Enter a page number, press the arrow keys, or jump to the next page with a visible change. The search wraps around. Tap the zoom percentage to reset the width.

PDF.js runs in the browser and loads from your Cairn host. The viewer does not upload PDFs to a comparison service. Each successful build consumes disk space. There is no automatic removal of older versions.

## Jump between PDF and source

Build a PDF from the dashboard or run a submission check. Open **SyncTeX** in the project details or in the single-version PDF viewer.

- Tap a source line, or choose a file and enter a line number, to highlight the corresponding area in the PDF. Tap the PDF text to select its source file and line. SyncTeX provides approximate locations, particularly for macros and floats.
- Use the version menu to inspect the source that produced a saved PDF. Only builds with a saved SyncTeX map support navigation. Regenerate older PDFs once to start a new version with a map. Proposal previews do not have maps.
- The source pane shows a read-only snapshot. **行を編集** opens that position in Overleaf CE's source editor when the current project still matches the snapshot. If the source has changed, rebuild first. The shortcut uses CE's document link and browser cursor position settings. Check it again after upgrading CE.

The host runs the TeX Live SyncTeX tool offline with the selected map. Cairn supports source files with the extensions `.tex`, `.sty`, and `.cls` under 1 MiB and compressed maps up to 32 MiB. A missing map leaves the PDF available for reading and comparison.

## Reference library

Open **文献** to manage a shared reference library. Select **ライブラリ** from a project's references page to keep that project as the citation destination.

1. Paste a DOI, an arXiv identifier, or an arXiv or alphaXiv paper URL. Verify the returned metadata and save. You can also enter metadata manually. The service queries [Crossref](https://www.crossref.org/documentation/retrieve-metadata/rest-api/) for DOIs and [arXiv](https://info.arxiv.org/help/api/index.html) for arXiv records. It only requests identifiers from these fixed providers.
2. Start from a PDF to inspect its metadata and first page on the host. You can choose to look up a detected identifier. Alternatively, attach a local PDF to an existing record or fetch its arXiv PDF. The service supports one PDF per record up to 32 MiB and 3,000 pages. Text extraction runs in an offline container with an 8 MiB output limit. Scanned images have no OCR. Full-text search shows the first matching page and links to it. PDF page navigation depends on the device's viewer. Queries of at least three characters use the trigram index. Shorter terms scan until the first match per PDF and can still read every page when absent. Existing attachments gain page ranges on startup without another PDF extraction.
3. Mark a paper unread, in progress, read, or planned for citation. Add a star, tags, private notes and related papers. Suggestions use shared words in titles and tags. Search includes metadata, tags, notes, summaries and indexed PDF text. Use the archive to hide papers or restore them. Permanent removal also deletes the attachment and local notes.
4. Select **原稿に引用** to prefill the project's BibTeX editor. Check the key and destination before proposing the addition. Approval creates a separate CE project. Copy the citation command for placement in the manuscript. The top-level BibTeX download includes all active records. The library stores structured metadata and generates entries on export.
5. Add a phrase in **新着を探す** to monitor the ten most recent arXiv matches. While running, Cairn checks every 15 minutes for searches due after six hours. It sends the registered phrases directly to arXiv and compares the returned identifiers locally. This watch never starts an agent or calls a language model. Request summaries separately for selected papers. Results stay in the watch list until the next refresh. Select individual papers to add them. Removing a watch stops future queries.

The library checks normalized titles, arXiv IDs and DOIs across active and archived items. It also checks PDF contents for exact duplicates. A duplicate leaves the existing record intact. Review similarly titled papers and preprint versions before citing. Metadata coverage varies by provider.

### alphaXiv and summaries

Use the [alphaXiv MCP integration](../cairn-local/README.md#use-alphaxiv-with-cairn-local) and cairn-local together in one agent session. The agent can search alphaXiv, import selected references and write a research summary to the local record. The alphaXiv tab also accepts pasted search results and links. Candidate extraction runs in the browser. Selecting a candidate fetches its metadata from arXiv.

To summarize a browser-created record, enable MCP sharing in its edit dialog. Expand the summary request section to copy a ready-to-use prompt. The agent uses a public paper ID for alphaXiv queries. Local PDF text requires a separate opt-in. The summary appears after the agent saves it and you reopen the record. Cairn runs no background model and stores no alphaXiv token. Review model output against the source.

Back up `~/.local/share/papers/library.sqlite` using the SQLite online backup API or stop the service before copying the database and its sidecar files. This database contains attachments, searchable text, watches and private notes. Project ZIP backups do not cover the library.

## Manage references

Open **参考文献** from project details to scan the current project's BibTeX files and TeX source. Search by key, author, title, year, or DOI. Copy a citation command or expand an entry's citations to open a line in CE.

- Filter by potentially unused entries, duplicate keys, or citations missing from the database. Counts refer to entries for duplicates and distinct keys for missing citations. Review the results before removing anything.
- Cairn scans all `.tex` files, including files outside the active document. It recognizes common citation commands, optional notes, multiple keys, `\nocite{*}`, and cross-references between entries. Custom macros, external libraries, and conditional TeX can give misleading results. A skipped file of 1 MiB or more, an unbalanced entry, or a detected dynamic citation suspends unused-entry suggestions.
- Add or edit one BibTeX record at a time. When there is no database, the first addition proposes a new `references.bib`. Include that file in your TeX bibliography configuration after approval. Only unique unused candidates offer a removal action.
- Each edit goes through the same source diff, optional PDF comparison, and approval as an AI suggestion. Approval creates a separate project. This workflow needs no MCP access. There is one pending proposal slot per project, and the resulting file must be shorter than 250,000 characters.

## Review AI suggestions

Agent access is off by default. Enable local MCP access in the settings of each project you want to share. A client using an external model may send the enabled manuscript and notes to that provider.

Run these commands from the repository root on the Cairn host, as the user running the service. Open a fresh Codex session after registration.

```bash
.local/bin/cairn-mcp --setup register
.local/bin/cairn-mcp --setup check
```

The agent can list enabled projects, read their text and build reports, and propose one file change at a time. To review a pending proposal, open the project on the dashboard.

1. Choose **修正案を確認** to read the source diff. Confirm the main TeX file and compiler, then select **原稿と修正案を比較**.
2. Inspect the two PDFs side by side or use **差分**. Both PDFs come from the same source snapshot with just the proposed edit applied to the second build. This leaves the project and its PDF history untouched.
3. Return to the proposal to dismiss it or approve it as a separate project. If the source changed after the agent read it, dismiss the stale proposal and request a new one.

Each preview build uses a disposable offline container with a 100-second time limit. Previews support pLaTeX, pdfLaTeX, LuaLaTeX, and XeLaTeX. They disable shell escape and ignore custom latexmk configuration. Results can differ from CE. Check the main file and build the approved copy in CE before submission. Cairn keeps the preview PDFs locally until you replace the preview, approve the proposal, or dismiss it.

See the [cairn-local guide](../cairn-local/README.md) for client configuration, tool arguments, and troubleshooting.

## Trace claims and freeze a manuscript

Open **主張・投稿版** from a manuscript, its research theme or a linked study. The owner manages these records. This feature runs locally without scheduled agent calls.

1. In the experiment notebook, link a study to the manuscript. Record the run's [reproduction details](../cairn-local/experiments.md#track-an-evaluation-from-python) before it finishes.
2. Choose **＋ 主張を登録**. Enter a claim or hypothesis and optionally select a TeX file and paste a unique, literal excerpt from it. Link one or more completed runs or library entries. Write down why the evidence supports the claim. Register separate locations for the abstract and conclusion if both need review.
3. Review flagged claims first. A new completed run of the same variant in the same study appears as a candidate, even when the conditions differ. Inspect its parameters and score. Select the evidence to keep and confirm your choice. An edited or missing excerpt, a revised or unavailable reference or run, and missing evidence each prompt review. Moving an unchanged excerpt within its file preserves the jump. Archive claims to exclude them from checks.
4. Use **最新原稿で再照合** after editing. Live experiment updates compare against the latest saved source. Writes recheck CE and reject stale reviews. The preflight report includes a separate claim check. This is a consistency check limited to registered excerpts and outputs marked by Cairn. It cannot infer scientific validity or discover arbitrary unmarked numbers. The timeline combines up to 100 recent notebook revisions, source and PDF versions, latest claim and reviewer updates, and frozen copies.
5. Run **投稿前チェック** on the exact source to build the PDF. Check the PDF, profile and warnings, then use **この版を固定** to name a private record. The record keeps the checked PDF and complete source ZIP, the check report and its conditions, and the evidence at freeze time, including cited run revisions and marked outputs. Later changes leave that record intact. **非公開の記録 ZIP** verifies the stored file digests and downloads those files plus `record.json` for offline inspection. This private archive contains paths, notes, and potentially identifying material. It excludes lab file contents and Library PDFs. Use **投稿用 ZIP** separately to generate delivery files. Freezing never submits anything or changes the manuscript phase.

## Plan research and respond to reviewers

- Open **研究テーマ** to group manuscripts, experiment studies, references from the Cairn library, deadlines and tasks. Add an assignee and handoff notes to each task. These fields do not dispatch work to agents. Studies linked to a selected manuscript appear automatically. Editing a theme never changes experiment sharing or agent access. Edits from another tab trigger a revision conflict. Archive a theme to keep its history off the active list.
- In **実験**, select a study and open **条件別グラフ**. Filter by method, conditions or code revision, sort by mean, and expand a bar to open the run evidence. The chart uses completed runs and shows sample SD for comparable seeds. Repeated or unknown seeds and dirty revisions stay separate. The existing LaTeX exporter still requires an explicit selection.
- Open **査読対応** for a manuscript. Enter a round, reviewer, comment and optional TeX filename. Cairn pins the source at first save. **修正差分** compares it with the current source until you resolve the comment. Resolution requires an answer and pins the comparison target. Reopening makes the target live again. Diff scope is UTF-8 TeX under 1 MiB per file. **回答書を保存** exports the selected round as Markdown and labels unresolved drafts. Only the owner dashboard can change these records.
- The research inbox also shows [Git change alerts](../cairn-local/git-sync.md#change-alerts) for approved links. All synchronization still requires explicit approval.

## Check a submission

Open the project details and choose **投稿前チェック**. Personal settings allow a general build check with an optional page limit and anonymity scan. For a venue-specific check, use **投稿規定を管理**.

### Submission profiles

1. Create one profile per venue, year, track or paper type, and submission stage. Initial submission, revision, rebuttal and camera-ready are separate stages. Profiles are reusable across projects. Duplicating a profile copies proposed values and clears the stage, evidence and confirmations.
2. Add each rule with its value, official HTTPS URL, section or page, and a short verbatim excerpt. Use the note for exceptions and scope. Save the draft. An agent can also [send an unverified draft](../cairn-local/README.md#suggest-submission-rules). Review any changes against the previous version before saving.
3. Open the official document and verify the venue, year, track, stage, units and exceptions yourself. Check the boxes for matching rules and confirm the selection. Cairn records your Tailscale identity and confirmation time. A URL alone cannot establish that a rule is official. Drafts and unconfirmed values remain unknown and never determine pass or fail.
4. Choose the revision from the project and run **PDF を生成してチェック**. Personal thresholds cannot override a profile. For blind review, enter any names or affiliations to look for. A result applies only to the listed conditions. There is no blanket certification of submission readiness.

| Profile condition | Evaluation |
| --- | --- |
| Whole PDF page limit | Counts every page, including references and appendices |
| PDF size | Compares the actual byte count with the selected decimal MB or binary MiB limit |
| A4 or US Letter | Checks dimensions on each page within one point, independent of orientation |
| All fonts embedded | Checks the embedding flags reported by pdffonts |
| Anonymity | Flags potential leaks and requires human review |
| Body-only limits, appendices, acknowledgments, layout, font size, abstract length and other conditions | Requires manual review against the recorded wording |

Missing measurements produce an unknown result. Expand each result to inspect its source. The server accepts only the current, active revision and checks it again before saving a build. Editing the rules resets all confirmations. Archiving stops new checks and restoring requires confirmation again. Checking for changes to external instructions is an explicit review task. Cairn does not poll venue websites.

### General diagnostics

- The check builds the current project in CE. A successful build adds a version to PDF history. The report links to that exact version. The page limit includes references and appendices.
- The build log supplies warnings about unresolved references, citations, duplicate labels, and overfull boxes. The source scan includes comments when looking for TODO and FIXME markers. It checks all `.tex` files under 1 MiB, including unused files, and reports file names and line numbers.
- The optional anonymity check flags author and affiliation commands, acknowledgments, contact details, and PDF author metadata. It searches extracted PDF text and metadata for your phrases. Inspect figures, links, self-citations, and text that cannot be extracted by hand. A clean result cannot guarantee anonymity.

Cairn keeps the latest report in the project's local `preflight.json`. The private `~/.local/share/papers/profiles.sqlite` database stores the profile revisions, pending suggestions, and project-specific report history including search phrases, evidence, confirmation records, source hashes, and PDF version IDs. Back it up with the rest of the workspace. Opening a previous result leaves the next check's settings unchanged. Rerun the check after manuscript or profile changes. The MCP tools have no access to the preview PDFs, search settings, or submission report. They can still read the source and ordinary build summary of enabled projects.

## Prepare a submission

Open **投稿用 ZIP** in manuscript details. Check the main file, compiler, file list and exclusions. A source change since loading the form requires a refresh. This never edits the working manuscript or uploads to a venue.

| Mode | Contents |
| --- | --- |
| Source | Selected files in their original layout. Inspect comments and unused assets before distributing. |
| Anonymous | Only `anonymous.pdf`. The build copy defines `\PapersAnonymous` and replaces simple literal `\author{...}` declarations. Enter identifying terms to check. Unreadable PDFs and detected identity signals block this export. |
| Camera-ready | `camera-ready.pdf` and its build sources under `source/`. The main file defines `\PapersCameraReady`. |

Use `\ifdefined\PapersAnonymous` or `\ifdefined\PapersCameraReady` in your template for venue-specific switches. The isolated compiler ignores custom latexmk settings. Check the final output visually, including figures, acknowledgments and PDF metadata. These checks cannot certify anonymity or venue compliance. Run the appropriate verified submission profile separately.

## Bring an existing project to Cairn

Follow the [agent migration guide](../cairn-local/migration.md) for Overleaf source exports, Git working trees, local manuscripts and historical experiments. Both MCP clients serve the same read-only guide through `cairn_migration_guide` with no arguments. The [ZIP checker](../cairn-local/verify-migration.py) compares staged files with the downloaded backup offline.
