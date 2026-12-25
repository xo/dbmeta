# D336. Cosmos DB reads the id and the partition key as columns

Status: Amends D228 and D233.

D228 and D233 said that a Cosmos DB container has no column, because a document declares no attribute. That is true of every attribute but two. Every document has an `id`, and a container declares the paths of its partition key. The two together identify a document, so a client needs both to write one. dbtpl asked for them, and the maintainers approved the change on 2026-12-25.

## The decision

`Columns` answers for Cosmos DB from `$document_key_paths`, a statement that dbimp v0.29.0 added for this. It returns one row for each path that identifies a document, and it reads no document, so D47 allows it. The model now answers 16 of the 80 kinds.

| Field | The id | A path of the partition key |
| --- | --- | --- |
| `Name` | `id` | the attribute, such as `author_id`, or the whole path when it is nested |
| `Ordinal` | 1 | the position in the key, counted from 2 |
| `DataType` | `string` | empty, because the service declares no type for it |
| `Nullable` | false | true, because a document can leave the attribute out |
| `PrimaryKey` | true | true |

- A partition key on `/id` gives one column. When `/id` is in a key and is not its last path, the ordinals have a gap.
- A nested path, such as `/address/city`, keeps its slashes as the name. A name that starts with a slash is a path. The driver cannot write to a nested attribute, and a plain name `city` hides that.
- The columns are the ones that a container declares, and not every attribute of its documents. A sample of the documents is still a read of the data, and the model takes none.
- `Constraints` does not list the key. It reads the unique keys of the one container of the URL, and a binding has one statement. `Column.PrimaryKey` is where a client finds the key.
- `Columns` lists every container of the database, as `Tables` does, and needs no container in the URL.

## What was measured

On 2026-12-25 on the emulator `cosmos-EN20261123`, with dbimp v0.29.0. The columns of the four containers of the fixture are right. So are the columns of a container with the key `/address/city`, and of one with the two paths `/tenant` and `/id`. The emulator refuses a partition key path with a quoted part, and the model reports such a path whole.

The hosted account was not measured, because its key is not on the machine that ran the tests. The conformance section of Cosmos DB was recorded on the emulator. It gained the six columns, and the two unique keys of `book`, which the test reads only for a product that has columns. `docs/BACKLOG.md` holds the run that is left.

The tests of the model now run on the emulator when `DBMETA_COSMOS` holds a URL with `insecure=true` and the database `dbmeta` exists. Four of them fail there, because the emulator leaves out the parts of a container that `docs/COVERAGE.md` names.
