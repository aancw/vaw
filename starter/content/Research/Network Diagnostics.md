---
title: Network diagnostics
description: A reproducible sequence for separating name resolution, transport, and application failures.
publish: true
aliases: [Network checks]
tags: [networking, reference]
---

Start with the smallest observation. Record the destination, the time, and the exact error before changing configuration.

## Resolve the name

Ask the configured resolver first. Compare the answer with the expected service address.

```bash
dig example.com A
dig example.com AAAA
```

## Inspect the connection

Use a short timeout and verbose output to distinguish a failed connection from an application response.

```bash
curl --connect-timeout 5 --verbose https://example.com/
```

### Read the result

| Observation | Next question |
| --- | --- |
| Name not resolved | Is the resolver reachable and is the name correct? |
| Connection refused | Is the service listening on the expected address? |
| Certificate error | Does the hostname match the certificate? |
| HTTP error response | What does the application log say? |

## Keep the evidence

- [ ] Record the command and timestamp
- [ ] Remove credentials from shared output
- [ ] Separate observations from hypotheses
- [ ] Repeat after one change at a time

For an example of a reproducible software workflow, see [[Working with Go]]. Return to [[index|the notebook]].

[Download the command checklist](assets/diagnostic-commands.txt).
