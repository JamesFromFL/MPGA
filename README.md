<p align="center">
  <img src="docs/media/banner.svg" alt="Make Project Great Again — P2RT, Phase 2 Rollback Tool" width="100%">
</p>

<h1 align="center">Miss the old lobby?</h1>

<p align="center">
  <strong>Bring back the last build of Project: Playtime before Forsaken.</strong><br>
  Switch to Incineration, put jump back on the wheel and keep your original installation within reach.
</p>

<p align="center">
  <a href="https://github.com/JamesFromFL/MPGA/raw/refs/heads/main/downloads/P2RT-Windows-x64.zip"><strong>Windows x64 ZIP</strong></a>
  &nbsp; · &nbsp;
  <a href="https://github.com/JamesFromFL/MPGA/raw/refs/heads/main/downloads/P2RT-x86_64.AppImage"><strong>Linux + Steam Deck AppImage</strong></a>
  &nbsp; · &nbsp;
  <a href="https://www.youtube.com/watch?v=G9fJrOoB78g">Watch the official Phase 2 trailer ↗</a>
  &nbsp; · &nbsp;
  <a href="downloads/SHA256SUMS.txt">Checksums</a>
</p>

<p align="center"><sub>Portable &nbsp; / &nbsp; Windows 10 &amp; 11 x64 &nbsp; / &nbsp; Linux x86-64 &nbsp; / &nbsp; Steam copy required &nbsp; / &nbsp; Unofficial</sub></p>

<p align="center">
  <img src="docs/media/quick-tour.gif" width="720" alt="P2RT walkthrough showing the main menu, player settings, the wheel-down jump preset and separate restore options">
</p>

## Your copy. Your controls.

Remember when you could jump with a flick of the wheel and still hit Space? **P2RT** brings that binding back. Want to revisit the old lobby and Destroy-a-Toy, too? **Phase 2 Rollback** takes you to [July 25, 2023](https://steamdb.info/depot/1961461/), the last Steam build before [Forsaken changed matchmaking](https://steamdb.info/patchnotes/12538641/).

<table>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/media/rollback.png"><img src="docs/media/rollback.png" alt="Phase 2 rollback instructions and Steam handoff"></a>
      <h3>Roll back without the folder shuffle</h3>
      Steam delivers the game. P2RT checks the download, backs up your installation and player data, then switches entire folders. Keep the old build handy for another round.
    </td>
    <td width="50%" valign="top">
      <a href="docs/media/restore.png"><img src="docs/media/restore.png" alt="Restore the original game or select a timestamped player backup"></a>
      <h3>Two ways back</h3>
      Restore the original game and keep your latest saves. Or pick a player backup by date and keep the build you're playing.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/media/editor.png"><img src="docs/media/editor.png" alt="Choose an individual GameUserSettings.ini value to edit"></a>
      <h3>Tune one setting at a time</h3>
      Pick a file, choose a setting and change its value. Prefer the whole file? Switch to <strong>Full INI</strong>. Apply saves your edits after a backup.
    </td>
    <td width="50%" valign="top">
      <a href="docs/media/wheel-jump.png"><img src="docs/media/wheel-jump.png" alt="Jump bound to SpaceBar and MouseScrollDown in Input.ini"></a>
      <h3>Scroll down. Jump.</h3>
      Click <strong>Add wheel down + Space</strong>, then <strong>Apply</strong>. The editor checks for conflicting bindings and leaves your other controls alone.
    </td>
  </tr>
</table>

## Take Phase 2 to the Deck

<p align="center">
  <a href="docs/media/linux.png"><img src="docs/media/linux.png" width="48%" alt="Linux P2RT finding the game on a simulated Steam Deck microSD library"></a>
  <a href="docs/media/linux-editor.png"><img src="docs/media/linux-editor.png" width="48%" alt="Steam Deck player settings with Space and mouse wheel down bound to Jump"></a>
</p>

**[Get the Linux AppImage](https://github.com/JamesFromFL/MPGA/raw/refs/heads/main/downloads/P2RT-x86_64.AppImage)** and open it in **Desktop Mode**. The tool runs natively on Linux. The game still runs through Proton.

1. Install Project: Playtime in Steam, launch it once with Proton to create the player folder, then close the game. Leave the microSD card mounted if you use one.
2. Save the AppImage outside your Steam library. In Dolphin, right-click it, open **Properties → Permissions**, check **Is executable**, then open it directly from Dolphin. Keep P2RT separate from Steam so it stays open when you exit the client.
3. Accept the notice. P2RT looks for native and Flatpak Steam libraries, including secondary drives registered in Steam. If more than one copy turns up, choose **Browse** and select the correct Steam library.
4. Follow steps 2 and 3 below. Paste the completion line into the app **before** you exit Steam. Use **Steam → Exit** before changing files, restoring a backup or opening the editor. Closing only the Steam window can leave it running.

<details>
<summary><strong>Launch from a terminal or troubleshoot an AppImage</strong></summary>

Run these commands from the folder containing the download.

```sh
chmod +x P2RT-x86_64.AppImage
./P2RT-x86_64.AppImage
```

If FUSE is unavailable, try [AppImage’s extraction fallback](https://docs.appimage.org/user-guide/troubleshooting/fuse.html).

```sh
./P2RT-x86_64.AppImage --appimage-extract-and-run
```

Use a regular desktop account on x86-64 Linux with GTK 3.24 and glibc 2.34 or later. The AppImage uses your desktop’s GTK libraries. The extraction fallback still needs those libraries. If the Steam console does not open automatically, open `steam://open/console` manually and paste the command P2RT copied.

A separate Steam download drive requires room for another copy on the game drive. P2RT checks free space before that copy. Keep both drives mounted until it finishes. If two [Proton prefixes](https://github.com/ValveSoftware/Proton/wiki/Proton-FAQ) contain saves, P2RT stops instead of guessing which profile to overwrite. Only backups for the selected prefix appear in Restore Backup.

</details>

## Get back to Phase 2

1. **On Windows, start with your Steam copy.** Install Project: Playtime from your Library. Extract [the ZIP](https://github.com/JamesFromFL/MPGA/raw/refs/heads/main/downloads/P2RT-Windows-x64.zip) outside the game folder and run `P2RT.exe`. Read the [notice](docs/media/consent.png) and agree to scan. If the scan misses your game, use [Browse or Rescan](docs/media/rescan.png).
2. **Let Steam get the build.** Open **Phase 2 Rollback → Copy & open Steam**. In Steam's Console tab, press **Ctrl+V**, then **Enter**. Wait for **Depot download complete**. Paste that whole line into P2RT before exiting Steam. The line is optional if the exact manifest is already cached.
3. **Make the switch.** Close the game, choose **Steam → Exit**, then click **Install Phase 2**. Confirm the two backup locations. Wait for P2RT to finish, then reopen Steam.

> [!IMPORTANT]
> [Steam has unlisted Project: Playtime](https://store.steampowered.com/app/1961460/PROJECT_PLAYTIME/). You'll need existing library access and permission to download the old build. P2RT contains no game files. A client rollback cannot bring back discontinued servers or guarantee working lobbies. See [Mob Entertainment's announcement](https://steamcommunity.com/app/1961460/announcements/).

<details>
<summary><strong>What happens to Steam updates?</strong></summary>

P2RT saves your previous preference and selects **Only update when launched** for this game. That stops unattended background updates. [Steam can still update on launch](https://help.steampowered.com/en/faqs/view/71AB-698D-57EB-178C), and verifying files can replace the rollback. **Restore Game Files** restores the prior preference. P2RT leaves other games and Steam's global settings alone.

</details>

<details>
<summary><strong>Where are my backups?</strong></summary>

| What | Where |
| --- | --- |
| Original game folder while Phase 2 is active | `<Steam library>\steamapps\ProjectPlaytime-Rollback-1961460\Original` |
| Cached Phase 2 after restoring | `<Steam library>\steamapps\ProjectPlaytime-Rollback-1961460\Phase2` |
| Windows player snapshots and location records | `%LOCALAPPDATA%\MPGA\P2RT\1961460\Backups` |
| Active Windows player data | `%LOCALAPPDATA%\Playtime_Multiplayer\Saved` |
| Linux player snapshots and location records | `$XDG_STATE_HOME/mpga/p2rt/1961460/Backups` or `~/.local/state/mpga/p2rt/1961460/Backups` |
| Active Proton player data | `<library>/steamapps/compatdata/1961460/pfx/drive_c/users/steamuser/AppData/Local/Playtime_Multiplayer/Saved` |

On Linux the game backup slots use the same folders under `steamapps/ProjectPlaytime-Rollback-1961460/`. The Proton prefix can be on internal storage even when the game is on a card. Player snapshots stay outside the prefix.

Open either backup folder from **Restore Backup**. Before restoring player files, P2RT saves the current ones. These local snapshots do not cover account inventory or server-side progress. Don't share your snapshots or Steam metadata.

</details>

<details>
<summary><strong>What if Input.ini is empty?</strong></summary>

Change one key binding in the game, apply it, then exit the game and Steam. Reopen the editor and use **Add wheel down + Space**. P2RT avoids writing a partial controls list into an empty file. If a key is already assigned elsewhere, review that binding first.

</details>

<details>
<summary><strong>What does the Steam command do?</strong></summary>

```text
download_depot 1961460 1961461 6133874248792856680
```

Steam downloads the historical Windows depot using your own account. P2RT never asks for your Steam password. A cached manifest enables file hash checks. The fallback completion line checks the path and manifest number, with a file count when provided. It cannot independently authenticate the download. Start with a clean download from your own Steam client.

</details>

---

**Keep an independent backup.** This unsigned community tool can change local files. Its authors are not responsible for data loss or damage. The Windows walkthrough and Linux screenshots use synthetic libraries. The Linux app was exercised at 1280 × 800 with a simulated microSD mount. Live Steam downloads, game launches, multiplayer and physical Deck behavior remain unverified.

[Windows recovery guide](README.txt) · [Build from source](BUILD.txt) · [Third-party notices](THIRD-PARTY.txt) · [AppImage runtime license](linux/AppImage-LICENSE.txt) · [Main menu](docs/media/main.png)

<sub>MPGA — Make Project Great Again. An independent fan project, unaffiliated with Mob Entertainment or Valve.</sub>
