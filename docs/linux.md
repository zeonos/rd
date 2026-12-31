# Linux viewer

RD for Ubuntu 24.04 and distributions based on it, such as Zorin OS 18 (x64).
It is a **viewer**: you connect from it to your devices. The computer it runs
on is not registered with the server, runs no background service and cannot
be reached.

## Install

Download the artifact `rd-linux-x64` from the newest "Linux client" run on
the repository's Actions tab, and unzip it. Then, in that folder:

```bash
sudo apt install ./rd-viewer_*_amd64.deb
```

Start **RD** from the menu, or run `rd`, and sign in as on Windows. Install a
newer package the same way; settings are kept in `~/.config/rd`.

## Remove

```bash
sudo apt remove rd-viewer
```

## How it differs from the Windows client

| | Windows | Linux |
| --- | --- | --- |
| Connect to devices | Yes | Yes |
| Be controlled | Yes (service) | No (`"conn-type": "outgoing"`, set by CI) |
| Scripts, inventory, updates from the console | Yes | No |

The build is `.github/workflows/linux-client.yml`, the package
`scripts/package-linux-deb.sh`.
