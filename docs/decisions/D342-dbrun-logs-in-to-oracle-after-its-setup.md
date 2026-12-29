# D342. dbrun logs in to Oracle after its setup

Status: Decided.

A start of Oracle in CI failed sometimes, with ORA-65048 and ORA-25728 or ORA-04021 on
`ALTER USER SYSTEM`. The readiness check of `dbrun` caused it. The check logged in as SYSTEM once a second
from the start of the container, and the setup of the gvenzl images resets the password of SYSTEM in that
time. A login can hold a lock on the user, and the statement then fails. The setup stops at the first error,
so the container stops too. `dbrun` then waited for its full timeout of 5 minutes.

## Decision

- The check of the gvenzl images logs in only when the setup is done. Each image follows the alert log with
  `tail` as its last step, so the check looks for a process that names the log. This covers 11g, 21c, 23ai,
  26ai, 18c and the 26ai server with network encryption.
- `dbrun` stops the wait when the container stopped, for every product. The error says so and ends with the
  log.
- 19c and Autonomous Database keep their checks. Their images are not from gvenzl.

## What was rejected

`healthcheck.sh` of the image reports that the setup still runs, but only in the images of Oracle Free. The
script in the Express images, 11g and 21c, looks only at whether the database is open, and the database is
open before the password is reset.

A second start after the error hides the cause, and it doubles the time of a start.

## Tests

Each round started a new container with four loops of a check beside the one of `dbrun`, which makes the fault
more frequent. With the old check, 2 of 12 starts of 21c failed and 0 of 12 of 26ai. With the new check, 0 of
12 failed for each. The `dbrun` of these rounds still had the old check, so one login a second stayed. The
counts are small, and the cause rests on the error and on the order of the steps in the image too.

A `dbrun` with the change then started 11g, 21c, 23ai and 26ai, once each. When a container was killed during
its start, `dbrun` stopped with the new error after 23 seconds. `TestWaitEndsWhenTheContainerStopped` covers
that too.
