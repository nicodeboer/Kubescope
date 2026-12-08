## Downloads

| Platform | File |
|---|---|
| Linux (x86_64) | `kubescope-linux-amd64.tar.gz` |
| macOS (Apple Silicon and Intel) | `kubescope-macos-universal.zip` |
| Windows (x64) | `kubescope-windows-amd64.zip` |

`SHA256SUMS` lists the checksums: `sha256sum -c SHA256SUMS --ignore-missing`.

Kubescope uses the kubeconfig you already have (`KUBECONFIG` or `~/.kube/config`) and starts read-only.

## First start

These builds are not code-signed yet, so your OS will warn you once.

- **macOS**: unzip, move `Kubescope.app` to Applications, then either right-click → *Open* → *Open*, or run
  `xattr -dr com.apple.quarantine /Applications/Kubescope.app`.
- **Windows**: unzip and run `kubescope.exe`. If SmartScreen appears, choose *More info* → *Run anyway*. Requires the WebView2 runtime, which is included in Windows 10 (recent updates) and 11.
- **Linux**: `tar -xzf kubescope-linux-amd64.tar.gz && ./kubescope`. Needs GTK 3 and WebKitGTK 4.1, e.g. `sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0` (Ubuntu 24.04+, Debian 13).
