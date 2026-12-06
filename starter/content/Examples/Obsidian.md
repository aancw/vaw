---
title: Obsidian examples
description: Links, callouts, embeds and diagrams in an ordinary Markdown note.
publish: true
created: 2026-12-06
tags: [examples, publishing/obsidian]
---

These examples are rendered from this note's Markdown. Use [[Research/Network Diagnostics#Inspect the connection|a heading link]] to jump to a specific section of another note.

## Callouts and highlights

> [!TIP] Publish deliberately
> Mark a note with `publish: true` when it is ready to be public. ==Review attachments too.==
>
> > [!WARNING]- Website filters and Git history
> > A publishing filter cannot hide private notes already committed to a public Git repository.

## Reuse a section

This section is included from [[Research/Working with Go]]. The source remains a single Markdown file.

![[Research/Working with Go#Handle errors at the boundary]]

## A diagram

```mermaid
flowchart LR
  Markdown[Markdown notes] --> Policy[Publishing policy]
  Policy --> HTML[Static HTML]
  HTML --> Host[Static host]
```

## Mathematical notation

For a graph with $n$ notes and $m$ links, an adjacency-list representation uses $O(n + m)$ space.

$$
\sum_{i=1}^{n} \operatorname{degree}(i) = 2m
$$

## Block references

A reproducible note records the command, its inputs and the observed result. ^repeatable

Link directly to [[#^repeatable|this block]] when a heading would be too broad.
