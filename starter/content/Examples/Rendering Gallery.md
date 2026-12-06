---
title: Rendering gallery
description: A visual reference for the Markdown, technical content, and local media supported by Fieldnotes.
publish: true
tags: [examples, publishing/rendering]
---

This page is a compact review surface for the built-in renderer. It uses ordinary Markdown and local files so it also works in an offline preview.

## Text and hierarchy

Paragraphs should stay comfortable to read across a long page. This sentence includes **strong emphasis**, *emphasis*, ~~removed text~~, `inline code`, and ==a highlighted passage==. Here is a link to [network diagnostics](../Research/Network%20Diagnostics.md) and an external link to [the Go project](https://go.dev/).

### Heading level three

#### Heading level four

##### Heading level five

###### Heading level six

The heading scale should remain clear even at deeper levels. A long heading can also wrap without pushing adjacent content off screen: Notes for investigating a complicated service failure across multiple network boundaries.

## Lists and quotations

- A short item
- A longer item with a nested checklist:
  - [x] Capture the command and timestamp
  - [ ] Check the result against a known baseline
    - Keep credentials out of shared output
- A final item with a [reference link](https://example.com/).

1. Resolve the name.
2. Inspect the transport.
   1. Record the timeout and destination.
   2. Repeat after changing one variable.
3. Read the application response.

> A useful field note separates what was observed from what is still a hypothesis.
>
> Keep enough detail for another person to reproduce the result.

---

## Callouts and inline tags

> [!NOTE] Reading the evidence
> Callouts should be easy to distinguish from ordinary quoted text.
>
> > [!TIP]+ Useful detail
> > Nested callouts can contain **formatted text**, lists, and links.

> [!WARNING]- Expand before sharing
> Check commands for tokens, private hostnames, and user data before publishing.

Inline tags remain connected to the tag index: #systems/network and #publishing.

## Code and terminal output

```go
package main

import "fmt"

func main() {
	message := "A short Go example with syntax highlighting"
	fmt.Println(message)
}
```

```json
{
  "site": "Fieldnotes",
  "static": true,
  "relationships": ["links", "backlinks", "tags"]
}
```

```sh
vaw build --config ./starter/vaw.yaml --output ./public/site --base-url https://notes.example.org/field-guide
printf '%s\n' 'Long commands should scroll horizontally or wrap when requested without widening the reading column.'
```

```text
INFO  2026-12-06T09:15:00Z  build started
INFO  2026-12-06T09:15:00Z  4 public notes discovered
WARN  2026-12-06T09:15:01Z  one optional remote URL was left untouched
INFO  2026-12-06T09:15:01Z  static output is ready
```

## Tables

| Observation | Likely layer | First check | Evidence to keep | Follow-up | Status |
| --- | --- | --- | --- | --- | --- |
| Name does not resolve | DNS | Query the configured resolver | Name, resolver, timestamp | Compare another resolver | Open |
| Connection is refused | Transport | Check listener and address | Destination and exact error | Verify service binding | Open |
| Certificate mismatch | TLS | Compare hostname and certificate | Certificate subject and expiry | Inspect proxy termination | Review |
| HTTP error response | Application | Check route and application logs | Request ID and response code | Reproduce with a safe request | Done |

On narrow screens, the table should scroll within its own region so the page itself remains usable.

## Links, footnotes, and reuse

Read [[Research/Network Diagnostics#Inspect the connection|the connection check]] or jump to [[#tables|the table above]]. A plain URL such as https://go.dev/doc/ should remain readable as a link.

This note reuses the shared checklist below.

![[Research/Working with Go#Handle errors at the boundary]]

The compact **footnote** points to a short note about reproducible evidence.[^evidence]

[^evidence]: Record the exact input and result, then remove anything private before publication.

## Images and attachments

The image is a small locally bundled fixture. Its dimensions provide a useful test for wide media and caption spacing.

![[assets/rendering-grid.png|640x360]]

- [Open the sample PDF](assets/rendering-sample.pdf)
- [Read the local text attachment](assets/rendering-transcript.txt)

The native audio and video controls should stay within the article width.

![[assets/rendering-tone.wav]]

![[assets/rendering-video.webm]]

## Diagrams and mathematics

```mermaid
flowchart LR
  Note[Markdown note] --> Policy[Publication policy]
  Policy --> Build[Static build]
  Build --> Site[Published page]
  Note -. "private note: excluded" .-> Site
```

Inline math: $O(n + m)$ for a note graph with $n$ notes and $m$ links; display math:

$$
\sum_{v \in V} \deg(v) = 2|E|
$$

## Long-form reading

Technical pages often combine explanation with examples, so paragraph rhythm matters. Keep each paragraph focused, use lists when steps need to be followed in order, and give code a distinct surface that does not compete with the prose.

When reviewing at desktop width, compare the article, explorer, and contextual panels. At tablet width, the article should gain room as secondary navigation moves out of the way. On a phone, controls should remain easy to reach, long code and tables should stay contained, and the page should not acquire horizontal overflow.
