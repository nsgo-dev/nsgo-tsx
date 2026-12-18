# Changelog fragments

A pull request with a change users can see records it here, in a file of its own, instead of in `CHANGELOG.md`, so pull requests do not conflict over it. Name the file after the change in kebab case, such as the branch's name (`keep-caret-after-paste.md`), and put each one-clause bullet, with its reference, under the Keep a Changelog type it is:

```markdown
### Fixed

- Keep the caret after a paste on Linux (#12 by @you).
```

The types are `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed` and `Security`; a fragment may hold several, and each bullet stays on one line. A change that makes apps edit their code, `nsgo.yaml` or commands to keep building or behaving as before starts with `Breaking:` and says how to update.

To release `X.Y.Z`, rewrite `CHANGELOG.md` as `# Changelog` and one `## [X.Y.Z] - YYYY-MM-DD` section edited from the fragments, `Breaking:` bullets first, delete the fragments, merge that, and tag `vX.Y.Z` on the merged commit once CI passed. The GitHub Release takes the section as its notes, and `CHANGELOG.md` keeps it until the next release rewrites the file; Releases hold the history.
