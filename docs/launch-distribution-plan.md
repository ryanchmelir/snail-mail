# Launch Distribution Plan

Prepared: 2026-06-04

This plan keeps launch distribution separate from product development. Do not
submit public directory/listing posts until the product is genuinely public.

## Launch Gate

Submit to public directories only after all of these are true:

- Invite gate is off for normal users.
- Stripe is in live mode.
- `ssh stamps.sh` works without a special invite username.
- At least one owner-run live paid order has completed end to end.
- Support inbox, admin lookup, and fulfillment monitoring are ready for
  strangers.
- Public preview assets are live:
  - `https://stamps.sh/brand/terminal-trove-preview.png`
  - `https://stamps.sh/brand/terminal-trove-preview.gif`
  - `https://stamps.sh/brand/stamps-public-launch-demo.gif`
  - `https://stamps.sh/brand/stamps-public-launch-demo.mp4`
  - `https://stamps.sh/brand/stamps-public-launch-demo.webm`
  - `https://stamps.sh/brand/stamps-public-launch-demo.tape`
  - `https://stamps.sh/brand/stamps-public-launch-demo-light.gif`
  - `https://stamps.sh/brand/stamps-public-launch-demo-light.mp4`
  - `https://stamps.sh/brand/stamps-public-launch-demo-light.webm`
  - `https://stamps.sh/brand/stamps-public-launch-demo-light.tape`

Before that point, use this packet only for draft preparation and private
first-user recruiting.

## Open-Source Requirement Posture

`stamps.sh` is not planned to open-source the core product repository.

Do not create a decoy public README repository just to satisfy an
open-source/public-repo field. That would be misleading and likely to annoy
reviewers.

Use this rule:

- If a site asks for a website, docs link, or optional GitHub URL, submit with
  `https://stamps.sh` and leave GitHub blank unless an intentionally public repo
  exists.
- If a site explicitly requires an open-source/public source repository for the
  tool itself, skip it or ask the site maintainer whether closed-source hosted
  SSH services are eligible.
- If a site merely creates a GitHub issue for the directory project, that is
  fine; the issue must still describe `stamps.sh` honestly as a hosted service.

## Submission Packet Index

- [Terminal Trove submission](terminal-trove-submission.md)
- [CLI Directory submission](cli-directory-submission.md)
- [ToolShelf submission](toolshelf-submission.md)
- [StackShare submission](stackshare-submission.md)
- [trmn submission](trmn-submission.md)

Create one new markdown file per future submission target, and link it here.

## Public Launch Demo Assets

Use these when a directory, launch post, or social surface accepts an animated
terminal demo:

- GIF: `internal/web/assets/stamps-public-launch-demo.gif`
- MP4: `internal/web/assets/stamps-public-launch-demo.mp4`
- WebM: `internal/web/assets/stamps-public-launch-demo.webm`
- VHS source: `internal/web/assets/stamps-public-launch-demo.tape`
- Light GIF: `internal/web/assets/stamps-public-launch-demo-light.gif`
- Light MP4: `internal/web/assets/stamps-public-launch-demo-light.mp4`
- Light WebM: `internal/web/assets/stamps-public-launch-demo-light.webm`
- Light VHS source: `internal/web/assets/stamps-public-launch-demo-light.tape`

Public URLs after deploy:

```text
https://stamps.sh/brand/stamps-public-launch-demo.gif
https://stamps.sh/brand/stamps-public-launch-demo.mp4
https://stamps.sh/brand/stamps-public-launch-demo.webm
https://stamps.sh/brand/stamps-public-launch-demo.tape
https://stamps.sh/brand/stamps-public-launch-demo-light.gif
https://stamps.sh/brand/stamps-public-launch-demo-light.mp4
https://stamps.sh/brand/stamps-public-launch-demo-light.webm
https://stamps.sh/brand/stamps-public-launch-demo-light.tape
```

The demo is generated with Charm VHS from the checked-in tape. It uses public
sample data only: no real names, real addresses, emails, invite tokens, checkout
tokens, provider IDs, or raw payment links.

Use the dark version when a surface expects terminal-native media. Use the light
version for white-background cards, posts, and pages where the asset should feel
more like paper. Both variants are rendered at 1200x900.

## Target Order

### 1. Terminal Trove

Link: https://terminaltrove.com/

Why: Best audience fit. It is specifically for terminal tools and asks for a
visual preview, which we now have.

Timing: First public directory submission after launch gate clears.

Owner action: Submit from the prepared Terminal Trove packet.

### 2. CLI Directory

Link: https://www.cli.directory/

Why: Strong fit for command-line tools if the submission accepts a website/docs
link for hosted closed-source tools. The submission flow creates a GitHub issue
from a short factual form.

Timing: Same day as Terminal Trove or the next day only if the form accepts a
website/docs link for hosted closed-source tools.

Owner action: Confirm the submission does not require a public source repo for
the product. If it does, skip it.

### 3. ToolShelf

Link: https://toolshelf.dev/

Why: Broader developer-tool directory with CLI/tooling categories.

Timing: After Terminal Trove and CLI Directory are submitted.

Owner action: Draft a dedicated ToolShelf packet before submission.

Prepared packet: [ToolShelf submission](toolshelf-submission.md)

### 4. StackShare

Link: https://stackshare.io/

Why: Useful for developer-tool discoverability and a durable product profile,
but lower launch energy than terminal-specific directories.

Timing: After the terminal/dev-tool directory submissions.

Owner action: Submit from the prepared StackShare packet if the form still fits
the product.

Prepared packet: [StackShare submission](stackshare-submission.md)

### 5. trmn

Link: https://trmn.sh/

Why: Strong terminal-tool discovery audience. The submission form is explicitly
for CLI/TUI-focused tools.

Timing: Hold unless trmn confirms closed-source hosted SSH apps are eligible.

Owner action: Do not submit with a docs-only repo. Ask trmn first, or skip.

Prepared packet: [trmn submission](trmn-submission.md)

### 6. Hacker News Show HN

Link: https://news.ycombinator.com/showhn.html

Why: Highest-upside audience for a novel SSH-native product.

Timing: Wait until the app is fully public, simple to try, and support is ready
for a burst. This should be treated as a launch moment, not a directory chore.

Owner action: Draft a Show HN post separately and review it for clarity and
humility before posting.

### 7. Product Hunt

Link: https://www.producthunt.com/launch

Why: Useful for a broader launch wave, especially once we have a crisp GIF and
some early proof that strangers understand the product.

Timing: Later than the niche terminal/dev-tool directories. Do not burn this
launch before we know activation is working.

Owner action: Draft Product Hunt copy, maker comment, images, and launch-day
reply plan separately.

### 8. AlternativeTo

Link: https://alternativeto.net/

Why: Long-tail discovery and comparison traffic. Lower launch energy, but useful
for people searching for ways to send letters or physical mail online.

Timing: Post-launch, after higher-signal developer channels.

Owner action: Draft a listing only if the submission flow supports a hosted web
service cleanly.

## Not Now

- Dev Hunt: skipped by owner; site quality is not worth the submission effort.
- ToolHunter: skipped by owner; site quality is not worth the submission effort.
- PrimeDev.Tools: skipped by owner; site quality is not worth the submission
  effort.
- Generic startup-directory farms: likely low signal.
- AI-tool directories: poor fit unless there is a clear developer-tools lane.
- Broad SaaS launch surfaces before invite gate is off and Stripe is live.

## Pre-Submit Checklist

Run this before each public submission:

- Search the target site for `stamps.sh`.
- Confirm `https://stamps.sh/healthz` returns `ok`.
- Confirm `https://stamps.sh/` shows `ssh stamps.sh`.
- Confirm image preview URLs return public image responses.
- Confirm Stripe is live and a live paid order has completed.
- Confirm support owner is ready to watch inbox/admin/logs for the next 24
  hours.
