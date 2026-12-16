# hopper

A terminal UI to hop between servers over SSH: a filterable list of the hosts
in your `~/.ssh/config` on the left, live SSH sessions in tabs on the right,
and an editor for the host options.

```
╭─ Servers 3 ──────────────╮ 1 web1   2 db-prod
│/ filter                  │╭─ web1 ─────────────────────────────────╮
│──────────────────────────││root@web1:~#                            │
│● web1 root@10.0.0.1      ││                                        │
│● db-prod db.internal     ││                                        │
│  bastion bastion.example ││                                        │
╰──────────────────────────╯╰────────────────────────────────────────╯
 TERMINAL  ctrl+g commands  ctrl+g s servers  alt+1…9 tabs
```

## Features

- **Uses your system `ssh`**: each tab runs the real `ssh <alias>` in a
  pseudo-terminal (ConPTY on Windows), so everything in your config works exactly like in a shell:
  `ProxyCommand`, `ProxyJump`, `ControlMaster`, agent forwarding, keys,
  `known_hosts`, `Include`, `Match`.
- **Filterable server list**: `/` filters by alias, host name and user.
- **Scrollback**: 10,000 lines of history per tab. Scroll with the mouse
  wheel or enter scroll mode with `ctrl+g [` (tmux-style). New output does not
  move the view while you read; typing anything jumps back to the live output.
- **Correct rendering** of colors (256 and true color), wide characters (CJK,
  emoji) and full-screen programs, thanks to Charm's terminal emulator
  [cvt](https://github.com/charmbracelet/cvt).
- **Tabs**: several sessions at once, even to the same host. Closed
  connections can be reopened with a single key.
- **Mouse support** (when the terminal provides it): click to select a host,
  double click to connect, click a tab to switch, middle click to close it,
  wheel to scroll. Mouse events are forwarded to programs that request them
  (vim, htop, mc, tmux, ...); in other full-screen programs the wheel scrolls.
- **Host editor**: create, edit and delete hosts. Common options have their
  own fields, any other option already in the block is listed too, and you can
  add new ones.
- **Safe config editing**: comments, ordering, `Match` blocks, global options
  and untouched lines stay as they are. Symlinked configs (e.g. synced with
  Syncthing/dotfiles) are written through the link, and a `config.bak` copy is
  kept the first time a file is changed in a session. Hosts in `Include`d files
  are edited in their own file.

## Install

Download the archive for your system from the
[latest release](https://github.com/dedo1911/go-hopper/releases/latest)
(Linux, macOS and Windows, amd64 and arm64), extract it and put `hopper`
somewhere on your `$PATH`.

With Homebrew (macOS):

```bash
brew tap dedo1911/go-hopper https://github.com/dedo1911/go-hopper
brew install dedo1911/go-hopper/hopper
```

Use the full name the first time: Homebrew 7 does not load casks from
third-party taps by their short name until they are trusted, and installing by
full name trusts it. Afterwards `brew upgrade hopper` keeps it up to date.

With Go:

```bash
go install github.com/dedo1911/go-hopper@latest   # installs as go-hopper
```

hopper runs the `ssh` client it finds on your `PATH`: OpenSSH on Linux and
macOS, and the built-in OpenSSH client on Windows 10/11 (`ssh.exe`, with its
config in `%USERPROFILE%\.ssh\config`). If you download the macOS binary
by hand, clear its quarantine flag first: `xattr -d com.apple.quarantine hopper`
(Homebrew does this for you).

Tabs need Windows 10 1809 / Windows Server 2019 or later. On older versions,
such as Windows Server 2016, hopper opens one connection at a time on the whole
console and comes back to the server list when it ends. These versions do not
include `ssh.exe`: install [Win32-OpenSSH](https://github.com/PowerShell/Win32-OpenSSH/releases)
and make sure it is on your `PATH`.

## Usage

```bash
hopper            # uses ~/.ssh/config
hopper -F ./cfg   # another config file (also passed to ssh -F)
hopper --no-mouse # leave the mouse to your terminal (native selection)
```

### Shortcuts

Every key typed in a terminal goes to the server. To give a command to hopper
from a terminal, press the prefix **`ctrl+g`** and then a key.

| Anywhere            |                                  |
|---------------------|----------------------------------|
| `alt+1…9`           | go to tab N                      |
| `alt+[` / `alt+]`   | previous / next tab              |
| `alt+s`             | toggle server list ↔ terminal    |

| Terminal: `ctrl+g` then… |                               |
|--------------------------|-------------------------------|
| `s` `tab` `esc`          | go to the server list         |
| `n` `p` `←` `→`          | next / previous tab           |
| `1…9`                    | go to tab N                   |
| `[` `pgup`               | scroll mode (history)         |
| `c`                      | new connection to same host   |
| `x`                      | close the tab                 |
| `r`                      | reconnect                     |
| `e`                      | edit the tab's host           |
| `k`                      | host key changed: trust the new key and reconnect |
| `b`                      | show / hide the sidebar       |
| `?`                      | help                          |
| `q`                      | quit                          |
| `ctrl+g`                 | send a literal `ctrl+g`       |

| Server list      |                                        |
|------------------|----------------------------------------|
| `↑↓` `j` `k`     | move                                   |
| `/`              | filter (`esc` clears)                  |
| `s`              | sort: file order ↔ A–Z (remembered)    |
| `v`              | show / hide user@host details (remembered) |
| `enter`          | connect, or jump to its open tab       |
| `c`              | always open a new connection           |
| `e` `n` `d`      | edit / new / delete host               |
| `tab` `ctrl+g`   | go to the terminal                     |
| `[` `]` `1…9`    | switch tab                             |
| `r`              | reload the config                      |
| `q`              | quit                                   |

| Scroll mode      |                                   |
|------------------|-----------------------------------|
| `↑↓` `j` `k`     | one line                          |
| `pgup` `pgdn` `b` `f` `space` | one page             |
| `u` `d`          | half a page                       |
| `g` `G`          | top / bottom of the history       |
| `q` `esc` `enter`| back to the live output           |

| Host editor      |                    |
|------------------|--------------------|
| `tab` `↑↓`       | move between fields |
| `ctrl+s`         | save               |
| `esc`            | cancel             |

Options that can repeat (`IdentityFile`, `LocalForward`, `RemoteForward`,
`DynamicForward`, `SendEnv`, …) are edited as a comma-separated list. Values
are written exactly as typed, so `ProxyCommand ssh -W %h:%p bastion` stays as is.

`alt` shortcuts need your terminal to send Option as Alt. By default macOS
terminals use Option to type special characters (`option+1` gives `¡` on a US
layout), so hopper never sees `alt+1`. Make only the **left** Option act as Alt,
so the right one still types characters such as `@ # [ ]` on Italian, German,
French and similar layouts:

- Ghostty: `macos-option-as-alt = left`
- iTerm2: *Settings → Profiles → Keys → Left Option key: Esc+*
- Terminal.app: *Settings → Profiles → Keyboard → Use Option as Meta key*
  (applies to both Option keys)

The `ctrl+g` prefix (`ctrl+g 1…9`, `ctrl+g n/p`, …) works in every terminal
without configuration.

### Settings

hopper keeps its own preferences (list sorting, hidden details) in
`~/.config/hopper/settings.json` (or `$XDG_CONFIG_HOME/hopper/`). They are
changed from the server list with `s` and `v`; your ssh config is never used
for them.

### Shared settings blocks

A `Host` block without a `HostName` is usually a set of options shared by
several aliases:

```
Host web-1 web-2
    User deploy
    Port 2222

Host web-1
    HostName 10.0.0.1
```

Such blocks are listed greyed out with all their names, and can be edited
with `e`. The other entries show the values ssh will actually use, inherited
ones included. In the editor, empty fields show the inherited value as a hint,
and a ⚠ marks options that ssh would ignore because an earlier block already
sets them (ssh keeps the first value it finds).

### Changed host keys

When ssh refuses to connect because the server's host key changed
("REMOTE HOST IDENTIFICATION HAS CHANGED"), the closed tab offers **`k`**: after
showing you the new key's fingerprint and asking for confirmation, hopper runs
`ssh-keygen -R <host>` on the known_hosts file ssh reported (a copy is kept as
`known_hosts.old`) and reconnects. Only accept it if you know why the key
changed (server reinstalled, new IP, ...): this warning is what protects you
from man-in-the-middle attacks.

### Mouse

| Where        | Action                                              |
|--------------|-----------------------------------------------------|
| server list  | click selects, double click connects, wheel scrolls, click on the filter starts filtering |
| tab bar      | click switches tab, middle click closes it, wheel cycles tabs |
| terminal     | click focuses it, wheel scrolls the history; events are forwarded when the remote program enables mouse reporting, and in other full-screen programs (less, man) the wheel sends arrow keys |
| host editor  | click a field to edit it, wheel moves between fields |

While hopper captures the mouse, select and copy text by holding **shift**
(most terminals) or **option** (iTerm2/Terminal.app on macOS) while dragging,
or start hopper with `--no-mouse`.

## Notes

- Full-screen programs (vim, less, htop) use the terminal's alternate screen,
  which has no history: scroll mode is available again once they exit.
- Make sure your local locale is UTF-8 (`LANG=en_US.UTF-8` or similar), so
  that ssh can forward it and remote shells accept non-ASCII input.

## Built with

[Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Bubbles](https://github.com/charmbracelet/bubbles),
[Lip Gloss](https://github.com/charmbracelet/lipgloss),
[cvt](https://github.com/charmbracelet/cvt),
[creack/pty](https://github.com/creack/pty).
