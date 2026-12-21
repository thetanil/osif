# Working on osif

## Releases

- A released version is frozen. Once a tag such as `v0.1.0` exists, never change what it names: not the tag, and not the spec, schema or tools as released under that version number.
- Any change after a release goes out under a new, higher version. Bump the version (spec title and `version` examples, schema file name and title, and the tag) before releasing again.
- Tags are annotated, named `vMAJOR.MINOR.PATCH`, and made on a commit of `main` whose CI passed.
