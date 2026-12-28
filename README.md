# <img src="./images/nxtools_logo.png" alt="nxtools logo" height="384" width="768" />
___

This tool is a CLI-driven client to Nexus Repository Manager 3 servers.<br>It will allow:
- authentication
- blob store ops (list, delete, create, compact)
- repo ops (list, create, delete, migrate, query type/supported formats)
- asset ops (list, info, upload, download, fetch, delete, cleanup)
- task ops (list, run, stop, create)
- dynamic shell completion (bash, zsh)
- more to come

**TABLE OF CONTENTS**<br>

[Basic Nexus Concepts](#concepts)

[Build / Install requirements](#build-install-requirements)

[Using the tool](#using-the-tool)
- [Shell completion](#shell-completion)

[Command summary](#command-summary)
- [Blobs operations](#blobs-ops)
- [Assets operations](#assets-ops)
- [Repositories operations](#repos-ops)
- [Tasks operations](#tasks-ops)

<a id="concepts"></a>
# Basic Nexus Concepts
Nexus Repository Manager (NxRM) is a repository tool to host all of your development artifacts, whether they are distro-specific binary packages (rpm, deb, etc), docker images, free form artifacts, etc

This tool is being developed while using NxRM OSS v3.90.2-06 so it does not support repo formats newer than that.
The tool will eventually support newer types as I become aware of the new formats. If you think that support is needed ASAP, you can drop me a line at the [Nxtools support email address](mailto:nxtools-support@famillegratton.net).


## Blob stores
The artifacts (called **assets**) are physically stored in blob stores; those stores can be filed-based (thus locally, on the NxRM host filesystem), or hosted on the cloud (GCP and AWS).<br>
`nxtools` currently only supports file-based blob stores

## Repositories
This is what everything in NxRM revolves around. Each repo uses its own specific format. To see which repo format is currently supported, have a look at the [doc](docs/ROADMAP.md)

## Assets
The basic block in NxRM. Every single piece (binary package, file, metadata, etc) that gets into a repo is an asset.

## Tasks
Tasks are executed on-demand or through an internal scheduler. `nxtools` can list, run and stop any task, and can create `blobstore.compact` ("Compact blob store") tasks directly; creation of other task types (e.g. repo reindexing) isn't implemented yet — see [Tasks operations](#tasks-ops)

## Roles and privileges
Roles are the basic access control items in NxRM and are heavily granularized. Privileges is a collection of roles grouped together for convenience.
Roles and privileges (or user management, for that matter) are not yet implemented in `nxtools`.

<a id="build-install-requirements"></a>
# Build/install requirements

You have three alternatives:
- [Install from source](#install-from-source)
- [Install from a binary package](#install-from-a-binary-package)
- [Build your own APK/DEB/RPM/PKGBUILD packages, then manually install those packages](#build-your-own-package)

Installing from source requires a bit more work in the sense that GO has to be installed on your system

<a id="install-from-source"></a>
## Install from source
1. Clone/fork the repo : either `git clone https://github.com/jeanfrancoisgratton/nxtools` or `git clone https://git.famillegratton.net:3000/devops/nxtools`
2. Ensure that you have the proper GO version, as stated in the `go.version` file in the root of the repo. Your GO version should be equal or higher than the one in that file. To ensure, run `go version`
3. cd to `src`, and then run: `./updateBuildDeps.sh`, to ensure that all build dependencies are up to date; this might be overkill, but I always run it nonetheless
4. run `./build.sh`. By default, the binary will be created in /opt (check the dir's permission ahead of running it). Examine that script, you can taylor the output as you see fit

<a id="install-from-a-binary-package"></a>
## Install from a binary package
The simplest way : just go in the RELEASES tab of the repo, select your format, download it, and then install through your package manager

<a id="build-your-own-package"></a>
## Build your own package
All format/distro-specific packaging scripts live under their own directories: __alpine (APK), __debian (DEB), __redhat (RPM), __archlinux (PKGBUILD).
I usually build my tools using "builder containers" for each format: `apkbuilder`, `debbuilder`, `rpmbuilder` and `archbuilder`. I'll leave you with homeworks, and will show you how to roughly reproduce my environment

### APKBUILDER : Alpine Linux
> Package requirements: abuild, alpine-keys, alpine-sdk, apk-tools, cpp, gcc, git, pax-utils
1. From the `__alpine` directory, run: `abuild -r`

This should give you an Alpine package located in the directory defined by `pkgdir` from the `APKBUILD` file

### DEBBUILDER : Debian-based distros (Debian, Ubuntu, Mint, etc)
> Package requirements: binutils, cpp, debhelper, devscripts, gcc
1. cd to `__debian`
2. Besides *binutils* (and of course the required GO version), you do not need any specific package. Have a look at `../go.version`, and `./1.install-build-deps.sh`.
3. Run `./2.build_binary.sh`
4. Copy the .deb file in a safe space, then run `./restore_repo.sh`

### RPMBUILDER : RedHat-based distros (RedHat, CentOS, Fedora, RockyLinux, OpenSUSE)
> Package requirements: binutils, cpp, gcc, make, rpm, rpmbuild, rpmdevtools
1. Most used operation will most likely be `make rpmcl`. Everything that needs to be known is in the Makefile.

### ARCHBUILDER : Archlinux-based distros
> Package requirements: base-devel, binutils, cpp, gcc, make
1. run `1.install-build-deps.sh` to ensure that all dependencies are installed
2. run `2.build-package.sh` to, well, build the package

<a id="using-the-tool"></a>
# USING THE TOOL

## Creating the environment file
This tool constantly works in "admin mode", and in order to avoid having to repeatedly log in, you must create a credential file (called an *environment file* here).<br>
You can have as many environment files as you wish, for as many users, servers, etc, that you need. If no filename or `-e` flag are set, the default `defaultEnv.json` file will be created in `$HOME/.config/JFG/nxtools/`

To create the environment file, it's simple as `nxtools env create [ENVIRONMENTFILE_NAME]`; remember that you choose a name other than `defaultEnv` you will need to provide that name whenever you invoke nxtools, like this:<br>
`nxtools -e ENVIRONMENTFILE_NAME command`

When you create your file, you will be prompted for a host, username, password and optional comments :<br>
<img src="./images/env_ls__env_info.png" alt="nxtools env ls ; nxtools env info devEnv"/>

## Using environment variables
The tool will eventually support environment variables such as NEXUS_HOST, NEXUS_USER, NEXUS_PASSWD, but the config management code needs a bit of cleanup before I implement this

<a id="shell-completion"></a>
## Shell completion
`nxtools completion bash` and `nxtools completion zsh` generate the completion scripts; `nxtools completion -h` shows how to install them.

Completion is dynamic: on TAB, the script asks the `nxtools` binary for candidates, which queries the server when needed. Besides command and flag names, it completes:
- repository names (shown with their format and type) wherever a command takes one, and the package names of that repository for `assets fetch`, `assets pkginfo` and `assets cleanup`
- blob store names (`blob rm`, `blob compact`, `repo create`, `task create blob-compact`)
- task IDs, shown with the task name; `task run` only offers tasks that aren't running, `task stop` only running ones
- environment file names, for `env rm`, `env info` and the global `-e, --env` flag
- the values of flags that take a fixed set of them (`repo create --format/--type/--writepolicy`, `task create blob-compact --schedule/--notify`, etc.), and local files or directories where a command expects them

A few things worth knowing:
- an `-e ENVIRONMENTFILE_NAME` typed on the command line is honoured: candidates come from that environment's server
- asset IDs and download URLs aren't completed: they are opaque and span every repository. Get them from `nxtools assets ls REPO_NAME`
- if the server is unreachable or returns an error, you simply get no candidates; completion gives up after 5 seconds rather than freezing the shell. To see the error, run what the script runs by hand, e.g. `nxtools __complete repo delete ""`
- if you installed a completion script from an earlier version, there is nothing to regenerate: the script always asks the binary, so upgrading `nxtools` is enough

<a id="command-summary"></a>
# COMMAND SUMMARY

<a id="blobs-ops"></a>
## Blob operations
We support add, remove, list and compact operations; update operations are not yet implemented. The current blob subcommands are:
<img src="./images/blobs_-h.png" alt="nxtools blobs -h"/>

### List blobs
Very simply: `nxtools blob ls`<br><br>
<img src="./images/blobs_ls.png" alt="nxtools blobs ls"/>

*A note about the Path column* : the column will not show any data for paths with relative values (that is: the blobstore path uses its default value, inside Nexus' $DATA_DIR)

### Delete blobs
`nxtools blob rm $BLOBSTORE_NAME`, as shown below<br><br>
<img src="./images/blobs_ls-rm-ls.png" alt="nxtools blobs rm"/>

*Note:* You will not be able to delete a blob store if Blobcount > 0 (that is: it is not empty)

### Create blob stores
Currently, only file-based stores are supported

```bash
[20:30:49|jfgratton@london:src]: nxtools blob add -h
Creates a blobstore from the server

Usage:
  nxtools blob add [flags]

Aliases:
  add, create

Examples:
nxtools blob add FLAGS blobstore

Flags:
  -h, --help            help for add
      --path string     File blob path
  -s, --softquota       Soft quota enabled or not
      --sqlimit int     Soft quota limit
      --sqtype string   Softquota type, 'spaceRemainingQuota' or 'spaceUsedQuota' (default "spaceUsedQuota")
      --type string     Blob type (file, gcp, amazon, azure, group) (default "file")

Global Flags:
  -e, --env string   Environment file to load in from $HOME/.config/JFG/nxtools (default "defaultEnv.json")
  -q, --quiet        Output will be as quiet as possible
```
A few notes, here:
1. Even though only the file-based type is currently supported, the --type flag is mandatory (so here, it'd be: `--type file`)
2. If you set `--sqlimit` and/or `--sqtype` are set but `--softquota` is not, those two parameters will be ignored
3. if `--path` is unset, the blob path will be the `$DATA_DIR/blobs/$blobstore_name`; the path can be absolute, or relative to `$DATA_DIR/blobs`

### Compact a blob store
`nxtools blob compact BLOBSTORE_NAME` runs the pre-existing "Compact blob store" task for that blob store now. Since a blob store has no format (a blob is a blob, regardless of what repo formats write to it), this command needs nothing beyond the blob store's name.

```bash
$ nxtools blob compact -h
Runs the pre-existing compact task for a blob store

Usage:
  nxtools blob compact BLOBSTORE_NAME [flags]

Examples:
nxtools blob compact [-e defaultEnv.json] pypiLocal

Flags:
  -h, --help   help for compact

Global Flags:
  -e, --env string   Environment file to load in from $HOME/.config/JFG/nxtools (default "defaultEnv.json")
  -q, --quiet        Output will be as quiet as possible
```

It hard-fails (rather than silently no-op'ing or queuing) if the blob store doesn't exist, if no compact task targets it yet (see [Create a task](#tasks-ops) below), or if that task is already running. The lookup matches the task by its actual configured target (`properties.blobstoreName`), not by name, so it works regardless of what the task happens to be called — including ones created by hand through the webUI.

<a id="assets-ops"></a>
## Assets operations
Some of the assets operations here work against repositories; both assets and repositories are kind of tightly-coupled. The supported (so far) operations are:
<img src="./images/assets_h.png" alt="nxtools assets -h"/>

### Assets listing
Lists assets in a given repo
`nxtools assets ls [-a] [-l] REPONAME`

The flags:
- [-a] : lists alternate info than the usual one
- [-l] : only lists the latest versions of all packages

As you see with the image below, listing assets in a docker registry would only show the manifests; showing all the assets pertaining to a specific image would yield way too much info.<br>
<img src="./images/assets_ls.png" alt="nxtools assets ls -l"/>

If you need to list images and tags, use my other tool, [dtools2](https://github.com/jeanfrancoisgratton/dtools2) :

### Upload an asset (package) to a repo
The syntax is: `nxtools assets upload REPO_NAME /PATH/TO/PACKAGE`

A few notes worthy of attention :
- The same package could be re-uploaded multiple times without triggering an error (ie: launching `nxtools assets upload MY_REPO MY_PACKAGE` 3 successive times is OK)
- If you were trying to upload a package of a wrong format (say RPM) in the wrong repo (say DEB) the current error message would be an http response 500. This will be enhanced in future versions
- `yum` and `apt` repositories do not rebuild their own metadata after a component upload (unlike `raw`, `alpine`, etc). `nxtools` now triggers that rebuild automatically right after a successful upload to those two formats — you no longer need to do anything extra. If the rebuild trigger itself fails, the upload is still reported as successful and a warning is printed instead (the asset did land in the repo; only the metadata refresh needs a retry, e.g. through the webUI, until NxRM exposes a proper REST endpoint for this)
- The `-r, --reindex` flag on this command is deprecated and now a no-op (kept only so existing CI invocations that pass it don't break); a warning is printed unless `-q` is set. It will be removed in a future version
- For the `alpine` format, `-d, --directory` is **mandatory** and must be `<version>/<repository>` (e.g. `-d edge/main` or `-d v3.21/community`) — it picks the coordinates Alpine clients will need to point at, so there is no longer a default; omitting it, or passing a value that doesn't split into exactly two segments, is rejected rather than guessed

### Download an asset (package) from a repo
All you need is the download url, from `ntxools assets ls REPO_NAME`, as shown below:
<img src="./images/assets_download.png" alt="nxtools download"/>

### Fetch the latest version of a package from a repo
When you just want the newest build of a package and don't care to look up its download URL first, use `fetch`. It takes a repository and a package name (not a URL), resolves the latest version, and downloads its asset(s) into the current directory:

`nxtools assets fetch REPO_NAME PACKAGE_NAME`

### Assets information

There are two commands to show information about an asset, one is ID-based, the other is package_name-based

#### Asset-based information:
This one gives the most comprehensive information about an asset, but since it is ID-based, it will only give info about that specific version of the package (a repo can hold multiple versions of the same package)<br>
You can fetch the asset ID using `nxtools assets [-l] [-a] REPOSITORY_NAME`

<img src="./images/assets_info.png" alt="nxtools assets info">

#### Package name-based information
The information provided here is of more limited use. This is a quick lookup helper to see how many versions of a given package exist in the repo. This is much less cluttered than using `assets ls` :

```bash
[1:52:22|jfgratton@london:src]: ./build.sh;nxtools-documentation assets pkginfo aptLocal nxtools
Building /opt/bin/nxtools
╭────────────────┬───────────┬────────┬────────────╮
│ Component name │ Version   │ Format │ Repository │
├────────────────┼───────────┼────────┼────────────┤
│ nxtools        │ 0.30.00-1 │ apt    │ aptLocal   │
│ nxtools        │ 0.40.00-0 │ apt    │ aptLocal   │
│ nxtools        │ 0.50.00-0 │ apt    │ aptLocal   │
│ nxtools        │ 0.60.00-0 │ apt    │ aptLocal   │
│ nxtools        │ 0.62.00-0 │ apt    │ aptLocal   │
╰────────────────┴───────────┴────────┴────────────╯
```
### Delete an asset
You first need to fetch the asset ID from `nxtools assets REPOSITORY_NAME`. This subcommand allows you to delete multiple assets in a single stroke :
<img src="./images/assets_rm.png" alt="nxtools assets rm">

### Clean up old versions of packages
`nxtools assets cleanup [-n] REPO_NAME [PACKAGE_NAME1 PACKAGE_NAME2 ...]` deletes every asset of the named packages, except those of their latest version. If no package name is given, **every package in the repository** is cleaned up.

Pass `-n, --dry-run` to see what would be deleted, without deleting anything. For example :
```bash
$ nxtools assets cleanup -n aptLocal nxtools
ℹ️ Would delete nxtools_1.6.0-1_amd64.deb (version 1.6.0-1)
ℹ️ Would delete nxtools_1.6.0-1_arm64.deb (version 1.6.0-1)
ℹ️ Dry run: 2 asset(s) would be deleted from aptLocal, 2 latest asset(s) kept
```

A few notes worthy of attention :
- The latest version is resolved the same way as `assets ls -l`, but separately for each architecture and directory (e.g. an alpine `<version>/<repository>` branch): if your `arm64` build lags behind the `amd64` one, the latest `arm64` build is kept, even though it is an older version. Likewise, a package published in both `edge/main` and `v3.20/main` keeps its latest build in each
- `yum` and `apt` repositories are reindexed once, after the deletions (see [Reindexing repos](#reindexing-repos) below)
- `raw` repositories (which carry no version information) and `docker` repositories (whose tags are not ordered versions) are refused, as are group repositories: run the cleanup against their member repositories instead
- A package name that isn't found in the repository is reported and skipped; it's an error only if none of the given packages is found. A blank package name (e.g. an unset shell variable) is rejected, and never means "all packages"
- Deletion stops at the first failure, which is reported; whatever was deleted before it is listed

<a id="repos-ops"></a>
## Repositories operations
The following operations are currently supported: list, create, delete, migrate, and querying a repo's type or the list of supported formats. Editing an existing repo is forthcoming.
<img src="./images/repos_-h.png" alt="repos -h">


### List repos
Again, very simply: `nxtools repos ls`
<img src="./images/repo_ls.png" alt="nxtools repos ls"/>

Add `--json` to emit the repository list as JSON instead of a table.

### List supported formats
`nxtools repos supported` lists every repository format known to Nexus, grouped by type, along with `nxtools`' support status for each.

### Create a repo
The syntax is: `nxtools repo create --format FORMAT REPO_NAME BLOBSTORE_NAME`

The most useful flags:
- `-f, --format` : recipe family (e.g. `yum`, `apt`, `maven`, `docker`, `alpine`, `npm`, ...) — mandatory
- `-t, --type` : `hosted` (default), `proxy` or `group`
- `-w, --writepolicy` : `ALLOW` (default), `ALLOW_ONCE` or `DENY`
- `-k, --keyfile` : existing PGP private key file — required for the `apt` format, unless `--sign` is used instead (ignored, with a warning, for `alpine`)
- `--sign[=PATH]` : generate a signing keypair instead of supplying one, register it with Nexus, and save both halves under `PATH` (default: current directory) — **mandatory** for `alpine` (Nexus never trusts a caller-supplied Alpine key, so there's no `-k` alternative for that format); optional alternative to `-k` for `apt`. `--sign` and `-k, --keyfile` are mutually exclusive
- `-p, --passphrase` : passphrase to protect the private key (supplied or `--sign`-generated)
- format-specific flags are also available (Maven version/layout policy, Yum repodata depth, Docker ports/subdomain, etc.); run `nxtools repo create -h` for the full list

### Query a repo's type
`nxtools repo type REPO_NAME` returns the format/recipe of an existing repository.

### Migrate a repo
`nxtools repo migrate OLD_REPO NEW_REPO` copies the contents of `OLD_REPO` into `NEW_REPO`. By default the source assets are removed after a successful migration; pass `-k, --keep` to keep them.

Pass `-l, --latest` to only migrate the newest version of each package, skipping older ones — the same latest-version resolution used by `assets ls -l` and `assets fetch`.

If `NEW_REPO` doesn't exist yet, it's created automatically from `OLD_REPO`'s configuration. For `alpine` and `apt` sources, that auto-created target needs a signing key, using the same `--sign[=PATH]` / `--keyfile PATH [--passphrase PASS]` flags (and the same rules) as `repo create` above — note `-k` means `--keep` on this command, not `--keyfile`. For `apt`, the source repo's actual distribution is also carried over to the new repo automatically. For `alpine`, since uploads now require explicit `<version>/<repository>` coordinates (see [Upload an asset](#upload-an-asset-package-to-a-repo) above), each migrated asset's own coordinates are read from its source path and carried over automatically — you don't need to (and can't) pass `-d` to `repo migrate`.

### Remove repos
Follows the usual pattern: `nxtools repo rm REPONAME`

**Please be aware that this operation is irreversible, and *will* delete non-empty repos**

### Reindexing repos
There is no longer a standalone `reindex` command. `yum` and `apt` repositories (the only formats that don't rebuild their own metadata) are now reindexed automatically by `nxtools assets upload` right after a successful upload — see [Upload an asset](#upload-an-asset-package-to-a-repo) above — and by `nxtools assets cleanup` once its deletions are done. All other formats (including Alpine, whose `APKINDEX` Nexus regenerates automatically on upload) never needed reindexing in the first place.

#### PRE-REQUISITES
`nxtools` does not yet create reindex tasks (unlike blob-compact tasks — see [Tasks operations](#tasks-ops)), so the automatic reindex calls upon a task that **has to already be present through the webUI**.
The task name has to follow this naming scheme: `_reindex_$REPONAME`, thus for the repo `dnfLocal`, you would need to have a task named `_reindex_dnfLocal` already present. If that task is missing, the upload (or cleanup) still succeeds and a warning is printed instead.

<a id="tasks-ops"></a>
## Tasks operations
`nxtools` can list, run and stop any scheduled task on the server, and can create `blobstore.compact` tasks directly (other task types still need to be created through the webUI, as described above).

```bash
$ nxtools task -h
Task-related sub-command

Usage:
  nxtools task [flags]
  nxtools task [command]

Aliases:
  task, tasks

Available Commands:
  create      Create a new scheduled task
  list        Lists all tasks defined on the server
  run         Runs one or more tasks now
  stop        Stops one or more running tasks
```

### List tasks
`nxtools task list [--running]` lists every task defined on the server (ID, name, type, state, schedule, last/next run, last result). Pass `-r, --running` to only show tasks currently in the `RUNNING` state.

### Run / stop tasks
`nxtools task run TASK_ID [TASK_ID2 ...]` and `nxtools task stop TASK_ID [TASK_ID2 ...]` act on one or more tasks by ID (as shown by `task list`). Both continue past individual failures — one bad ID doesn't block the rest — and report every ID that failed at the end.

### Create a task
Only `blob-compact` is currently supported: `nxtools task create blob-compact TASK_NAME BLOBSTORE_NAME`.

```bash
$ nxtools task create blob-compact -h
Creates a "Compact blob store" task

Usage:
  nxtools task create blob-compact TASK_NAME BLOBSTORE_NAME [flags]

Examples:
nxtools task create blob-compact [-e defaultEnv.json] MyCompactTask pypiLocal --schedule weekly --start-date 2026-09-20T02:00 --days 1,4

Flags:
      --cron string         Cron expression; required when --schedule=cron
      --days ints           Recurring days: 1-7 for weekly (1=Sunday), 1-31 or 999 (last day) for monthly
      --disabled            Create the task in a disabled state
  -m, --email string        E-mail address for task notifications
  -h, --help                help for blob-compact
  -n, --notify string       When to notify: failure, success+failure (no effect without --email) (default "failure")
  -o, --older int           Only compact blobs older than this many days
  -s, --schedule string     Schedule type: manual, once, hourly, daily, weekly, monthly, cron (default "manual")
      --start-date string   Start date/time (2006-01-02, "2006-01-02 15:04" or 2006-01-02T15:04); required unless --schedule=manual
      --tz string           Timezone offset, e.g. -05:00 (defaults to the local machine's current offset)
```

Notes:
- `-m, --email`, not `-e` (that shorthand is already taken by the global `--env` flag)
- `--schedule` accepts every schedule shape Nexus itself supports; each requires its own subset of flags — `once`/`hourly`/`daily` need `--start-date`, `weekly`/`monthly` also need `--days`, and `cron` needs `--cron` instead of a start date. Flags that don't apply to the chosen schedule are ignored with a warning rather than rejected outright
- creation hard-fails if the blob store doesn't exist, or if a `blobstore.compact` task already targets it — nxtools checks the *actual configured target* of every existing compact task (not just ones matching a naming convention), so it won't let you create a silent duplicate even if the pre-existing task was made by hand through the webUI under an unrelated name