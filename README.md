# shtl

(Pronounced like shuttle)

A small remote build, run, and serve tool. 
Syncs your project to a more powerful machine, builds there, and pulls the artifacts back.

## Install

```bash
go install github.com/will-hellinger/shtl@latest
```

## Usage

```bash
shtl build [args...]  #sync, build on remote, pull artifacts
shtl run [args...]    #sync, run command on remote
shtl serve [args...]  #sync, forward ports, run serve command
shtl sync              #push changed files to remote
shtl check             #check connectivity and preview sync
shtl config gen        #generate a shtl.toml
```

Add `--profile <name>` (or `-p`, or set `$SHTL_PROFILE`) to any command to apply a `[profiles.<name>]`
block from `shtl.toml` on top of the base config — e.g. `shtl build --profile gpu`.
