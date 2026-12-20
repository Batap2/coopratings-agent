# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

## What is signed

Only `CoopRatings-Agent.exe`, published in this repository's [releases](https://github.com/Batap2/coopratings-agent/releases). It is built from the tagged source of this repository by GitHub Actions, on GitHub-hosted runners ([release workflow](.github/workflows/release.yml)), then signed through SignPath. Every release is approved by hand before it is signed. The SHA-256 checksum published with each release is the one of the signed exe.

The exe is compiled from this repository's source and its Go dependencies, all open source (see [go.mod](go.mod)). It embeds one unmodified third-party binary, through the [go-webview2](https://github.com/jchv/go-webview2) library: `WebView2Loader.dll` from Microsoft's WebView2 SDK (BSD 3-Clause license, signed by Microsoft). The app writes it next to the installed exe so that Windows loads it.

## Team roles

- Committers and reviewers: [Batap2](https://github.com/Batap2)
- Approvers: [Batap2](https://github.com/Batap2)

## Privacy policy

This program sends data only to the CoopRatings server the user signs in to (by default [coopratings.duckdns.org](https://coopratings.duckdns.org)), and only once the user has signed in:

- **Sent:** the names of the games it recognises (or of programs that look like a game, so the server can check them), and the day and duration of each play session. Sign-in sends the user name and password typed in the login window.
- **Never sent:** the time of day the user plays, file paths and folder names of the computer, its name, the Windows user name, the other programs running.

To check for updates, the program contacts GitHub (api.github.com and github.com) once a day, sending no personal data; see the [GitHub privacy statement](https://docs.github.com/site-policy/privacy-policies/github-general-privacy-statement).

The user can stop all of this at any time:

- **Sign out** (app window or tray icon): nothing is sent any more.
- **Quit** the app (tray icon), or turn off *Lancer au démarrage* (start with Windows).
- **Uninstall**: Windows *Settings > Apps > Installed apps > CoopRatings Agent > Uninstall*, or *Désinstaller* in the app window. The app's sign-in token is revoked on the server and the app's folder (`%LOCALAPPDATA%\CoopRatingsAgent`) is deleted.
