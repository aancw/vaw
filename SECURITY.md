# Security

vaw is pre-release. Do not rely on it as an access-control system. Review generated output before publication. Report suspected vulnerabilities privately through the repository owner's available private reporting channel; do not include private vault content in public issues.

Publication filters affect website output only. They cannot remove secrets already committed to Git, deployed, cached or archived. Use a dedicated public-content repository, or carefully control access to a private repository and its CI artifacts. Preview URLs are public unless the hosting provider enforces access control.

Raw HTML is disabled. Scripts/plugins are never executed. Symlinks, path escapes and active SVG attachments are rejected. Only referenced eligible assets are copied. Owner custom CSS is trusted configuration. A public note can itself contain sensitive prose or URLs; filtering cannot detect every manually written sensitive string.

Output replacement is allowed only outside the vault and into empty or generator-marked directories. Do not forge `.vaw-output` markers in directories containing valuable files. Never run concurrent builds into the same destination. Failed builds preserve the previous complete output; after a failed unpublishing build, that prior output can still contain previously public content. Resolve the error and rebuild before deploying.

Static hosting headers and host-level access rules are defense in depth, not a replacement for publication policy. Client-side passwords are not a security boundary.
