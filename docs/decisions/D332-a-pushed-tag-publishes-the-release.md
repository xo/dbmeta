# D332. A pushed tag publishes the release

Status: Decided.

The maintainers decided on 2026-12-25 that every project publishes its GitHub releases from a workflow. Until then a person or an agent made each release of dbmeta by hand after the tag.

## What was decided

`.github/workflows/release.yml` starts when a tag that begins with `v` is pushed. The title of the release is the tag, and the notes are the message of the tag, as in the earlier releases. It uploads no file, because dbmeta is a library.

The tag must be annotated, because a lightweight tag has no message. The workflow stops on a lightweight tag. v0.55.11 is one.

The approval of the push is the approval to publish. The workflow does not run the tests and does not wait for them, so push the tag only after CI passes on its commit.

A person can also start the workflow from the Actions page and name a tag that exists. That publishes a tag that was pushed before the workflow was there.
