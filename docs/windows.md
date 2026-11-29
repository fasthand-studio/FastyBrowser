# Fasty for Windows

The Windows build lives in `windows/`. It is a separate Go module (`fastybrowser-windows`), so the Linux
build in `src/` is not touched by it and does not need it. Current version: **1.5.1**.

## What it is

Linux Fasty is Go on GTK 4 and WebKitGTK. WebKitGTK does not run on Windows, so the Windows build uses
**Microsoft Edge WebView2** (the Chromium-based web control that ships with Windows 11 and current
Windows 10) to draw pages, and draws its own window around it in the same design as Linux. It is pure Go
(no cgo, no C compiler, no Windows SDK) plus a small TypeScript bundle for the voice screen.

Pages are drawn by Chromium here, so the Linux statement "no Chromium" does not apply to Windows.

## Requirements

- Windows 10 or Windows 11, 64-bit (x64). WebView2 supports both; **only Windows 11 has been tested**.
- The Microsoft Edge WebView2 Runtime (already on Windows 11 and up-to-date Windows 10):
  <https://go.microsoft.com/fwlink/p/?LinkId=2124703>.
- For voice search: a microphone. The speech engine (whisper.cpp) is part of the installer; the speech
  model (56 MB English, or 181 MB for better accuracy and other languages) is downloaded once, on first use,
  with a pinned checksum.
- No administrator rights are needed; the installer installs for the current user.

## Same as Linux

| Linux feature | Windows |
| --- | --- |
| Tabs down the left, or across the top (`Ctrl+Shift+S`) | Yes, same layout, colours, sizes and light/dark palette |
| Resizable sidebar, fold it away (`Ctrl+S`), peek when folded | Yes (drag the edge; move the pointer to the left edge to peek) |
| Pinned tabs as tiles, drag to reorder | Yes |
| Spotlight: a search pop-up over the page (`Ctrl+T`, `Ctrl+L`, `Ctrl+K`, click the address field) | Yes, a pop-up over the page, which is dimmed (no blur), as on Linux |
| Suggestions from tabs, bookmarks, history | Yes |
| Private tabs (`Ctrl+Shift+N`) | Yes: each is its own profile, deleted when the tab closes |
| Reopen closed tab, duplicate tab, jump to tab `Ctrl+1` to `9` | Yes |
| Bookmarks, history | Yes (own pages, search, remove), bookmark import from an HTML file |
| Sleeping tabs (5 minutes by default) | Yes |
| Session restore | Yes (pinned tabs included) |
| Shield (ad and tracker blocking), pause it per site | Yes: EasyList and EasyPrivacy rules plus the hosts list (see below) |
| Menu (three dots) | The same items as Linux; everything else is in Settings |
| Downloads button and panel, site-info card, loading line, link address at the bottom | Yes |
| Hide Something / What Is Hidden Here (`Ctrl+Shift+H`, `Ctrl+Shift+U`) | Yes: click an element to hide it on that site, bring it back in Settings |
| Clean links (strip `utm_*`, `fbclid` ...) | Yes |
| Reading mode (`Ctrl+Shift+R`) | Yes, the Linux `reader.js` |
| Picture in picture (`Ctrl+Shift+P`, button on a video) | Yes, Chromium's own (checked that it is available, not the window itself) |
| Authenticator, one-time codes (`Ctrl+Shift+A`) | Yes: TOTP, SHA-1/256/512, 6 to 8 digits; stored encrypted with Windows DPAPI |
| Find, print, zoom, inspector | Yes, through WebView2 (`Ctrl+F`, `Ctrl+P`, `Ctrl++`, `F12`) |
| Settings (as a pop-up) | Yes, see below |
| Keyboard shortcuts | Same keys (see the Keyboard Shortcuts page in the app) |
| Passkeys | Provided by WebView2 and Windows Hello; not checked here |

### Settings

Opens as a pop-up in the middle of the window (`Ctrl+,` or the menu), over the dimmed page.

- **General**: search engine (the eight Linux engines plus a custom address with `%s`), appearance
  (system, light, dark), tabs down the left or across the top, sidebar width, default page zoom, restore tabs
  on start, sleep time for unused tabs, smooth scrolling and hardware acceleration (next launch), make Fasty
  the default browser (opens Windows' Default apps), downloads folder.
  Also here: accent colour (Windows accent, blue, purple, green, orange, red, graphite), voice language and
  quality (and the model download), the Downloads folder and panel, and Updates.
- **Privacy**: Shield on or off, EasyList, EasyPrivacy and the extended hosts list, clean links, sites where
  Shield is paused, hidden elements per site, clear everything (history now; cookies and cache are deleted when
  Fasty restarts), import bookmarks, the Authenticator.
- **Open Source**: the licenses of what Fasty uses.
- **About**: version and what draws the pages.

**Updates.** Fasty asks GitHub (`fasthand-studio/FastyBrowser`, releases tagged `windows-v*`) once a day, if
allowed, whether a newer version exists. "Update now" downloads the installer, checks its SHA-256 against
`SHA256SUMS-windows.txt` from the same release, and runs it quietly; Fasty restarts on the new version. A file
that does not match is deleted, not run.

**Shield.** Rules in the EasyList format (network rules with `$script`, `$image`, `$third-party`, `$domain=`,
exceptions `@@`, and element-hiding rules) are read from `easylist.txt` and `easyprivacy.txt`, downloaded from
`easylist.to` and refreshed weekly. Rules that need a scripting engine (scriptlets, redirects, `:has-text`) are
skipped rather than guessed. Matching takes about a microsecond per request with 60,000 rules.

## New on Windows

**Voice search.** The microphone button in Spotlight and in the address field opens voice search inside the
pop-up. It uses the Dictation Dune component: your voice level is a mound of glyphs at the bottom of
the box and each recognised word flies out of it into the text. Stop talking (or press stop) and it searches.
The page records the microphone, and the open Whisper model (whisper.cpp, MIT) runs on the PC and turns it
into words: no audio and no text leave the computer after the one-time model download. It listens until you
pause, shows words as it decodes, and reports plainly if the microphone is muted, missing, or blocked by
Windows privacy settings (with a button to open the right Settings page). If the engine files are missing it
falls back to the recognizer that ships with Windows (`windows/voice/voice.ps1`), which is much less accurate.

## Not done yet (compared with Linux)

Extensions, the agent socket, GPU video decoding setting, scriptlet-based ad blocking (YouTube ads that are
removed by scripts), a choice of downloads folder (WebView2 saves to Downloads), tracking-prevention and
spellcheck switches, the Authenticator's PIN, import and export, passkey management, ARM64, and code signing.

## Tested

`fasty.exe --selftest` starts the real app against a local web server and checks 34 things: page loading and
titles, Shield blocking, `window.open`, address input, back and forward, `javascript:` input being searched,
the Spotlight and its page snapshot, suggestions, opening from Spotlight in a new tab and in the current
tab, reading mode, bookmarks, history, bookmark import, the Authenticator (code and encrypted file), pinning,
private Spotlight and private tabs (no history), reopen closed tab, the Settings pop-up and the top layout,
a custom search address, folding and peeking the sidebar, voice search receiving words inside Spotlight,
the microphone being recorded and streamed to the speech engine (a real input device, opt-in with
`FASTY_SELFTEST_MIC=1`; skipped otherwise),
hiding and showing elements, the picker, picture in picture and page zoom being present, pausing Shield for one
site, full screen, sleeping and waking tabs, clearing browsing data, session saving, and closing every tab.
All pass on Windows 11 (build 26300).

Unit tests cover address handling, search engines, settings, Shield, bookmarks, history, suggestions, hidden
elements, bookmark import, TOTP against the RFC 6238 test vectors, the EasyList engine, the update version
logic, the downloads list and the voice activity detector. An opt-in integration test feeds a recorded
sentence to the real Whisper engine ("Search for cheap flights to London" is heard correctly in about a
second on a desktop CPU).

The installer was installed, run (self-test from the installed copy) and uninstalled with nothing left behind.

**Not tested:** Windows 10, a person speaking into a microphone (the test uses synthesized speech), other
languages, the picture-in-picture window itself, dragging the sidebar edge by hand, and Windows without the
WebView2 Runtime (the installer warns in that case).

## Build

Needs Go 1.27 or newer. Node is only needed to rebuild the voice bundle (`windows/ui-src`, the built
`windows/ui/voice.js` is committed). Inno Setup 6 is only needed for the installer
(`winget install JRSoftware.InnoSetup`).

```powershell
cd windows
.\build.ps1                      # vet, test, build dist\fasty.exe
.\build.ps1 -Installer -Zip      # also the installer and the portable zip
.\build.ps1 -SelfTest            # also run the in-app self-test (opens a window for about a minute)
```

Output: `windows/dist/fasty.exe` (about 8.5 MB), `windows/dist/installer/Fasty-Setup-<version>-x64.exe`
(about 4.6 MB) and `windows/dist/Fasty-<version>-x64-portable.zip`. CI workflows are in `windows/ci/`
until they can be copied to `.github/workflows/` (see its README).

To rebuild the voice bundle: `cd windows/ui-src && npm install && npm run build`.

Measure memory and idle CPU with `windows\tools\bench.ps1 -SleepMinutes 0` and `-SleepMinutes 5`.

## Data

- Settings, session, bookmarks, history, hidden elements, Authenticator accounts (encrypted): `%AppData%\FastyBrowser`.
- Web data (cookies, cache): `%LocalAppData%\FastyBrowser\WebView2`.
- Log: `%LocalAppData%\FastyBrowser\fasty.log`.

## Performance

Chromium flags `--disable-background-networking --no-pings --disable-breakpad` cut idle background work, and
sleeping tabs free the page of tabs you are not using. Measured on the development PC with five real
sites open (one run each, so treat as indicative; page weight varies between runs):

| Setting | Working set | Private memory | Idle CPU (all cores) |
| --- | --- | --- | --- |
| Sleeping tabs off | 1109 MB | 641 MB | 0.24 % |
| Sleeping tabs on (default) | 613 MB | 336 MB | 0.10 % |

These were measured on 1.2.0; 1.3.0 adds one more web view (the glass pop-up), kept hidden until used.
Helium (<https://github.com/imputnet/helium>) patches the Chromium source tree. Fasty on Windows does not
build Chromium, so those patches do not apply; only runtime flags and tab sleeping are used here.

## Security notes

- The browser's own pages are served from a loopback-only server with a random path token, and the app
  accepts privileged messages (settings, bookmarks, voice, Authenticator) only from that origin. Web pages
  can only report their title, address, shortcuts and the element you chose to hide.
- Only the browser's own pages get the microphone, without a prompt. Websites keep WebView2's normal prompt.
- The blurred picture behind Spotlight is a snapshot of the window kept in memory only while the pop-up is open.
- Authenticator accounts are encrypted with DPAPI (tied to your Windows account). The file is useless on
  another account or PC.
- `javascript:`, `data:` and `file:` text typed in the address field is searched, never run.

## Vendored library

`windows/third_party/go-webview2` is a copy of `github.com/wailsapp/go-webview2` v1.0.23 (MIT). Patches
remove calls to `os.Exit` and `log.Fatal` that made any single WebView2 error close the whole browser, and
stop late resizes from touching a closed view; see `FASTY-PATCHES.md` there. WebView2 itself is Microsoft's
and is not redistributed. The Dictation Dune component (`windows/ui-src/dictation-dune.tsx`) is by Louis
Studios, used as supplied apart from removing its decorative drop shadow.

## Installer

`windows/installer/fasty.iss` (Inno Setup). Per-user by default, Start Menu entry, optional desktop
shortcut, optional entry in Windows *Default apps* (you still choose the default browser yourself), a clean
uninstall, and a check for the WebView2 Runtime.
