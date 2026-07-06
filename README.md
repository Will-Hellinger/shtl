# shtl

(Pronounced like shuttle)

A small remote build and serve tool. 
Syncs your project to a more powerful machine, builds there, and pulls the artifacts back.

## Install

```bash
go install github.com/will-hellinger/shtl@latest
```

## Usage

```bash
shtl build          #sync, build on remote, pull artifacts
shtl serve          #sync, forward ports, run serve command
shtl sync           #push changed files to remote
shtl check          #check connectivity and preview sync
shtl config gen     #generate a shtl.toml
```
