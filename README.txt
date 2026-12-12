P2RT  /  Phase 2 Rollback Tool  /  2.0.0  /  Windows x64
MPGA  •  Make Project Great Again

REWIND TO INCINERATION

P2RT switches an existing Steam copy of PROJECT: PLAYTIME to the last
Phase 2 build before Forsaken. It can restore your game and your player
files separately. It also edits the game's local INI settings.

This is an unofficial, unsigned utility. Use at your own risk. The authors
are not responsible for lost data or damage to your game installation.
Keep a separate backup of files you care about. The tool makes changes
only after you agree and choose an action. A rollback cannot restore
online services or guarantee that a lobby will be available.

BEFORE YOU START

• You need a Steam account with access to the game and its historical
  download. Steam has unlisted the game. P2RT cannot add it to your library.
• Extract the ZIP outside the game, depot and backup folders. Open P2RT.exe
  as your normal user. No installer or admin access is required.
• Click I agree to scan. If you have the game, install it through your Steam
  Library and click Rescan. Browse also accepts a Steam library folder.
• Allow space for another game copy and your player backups. If the Steam
  client and the game are on different drives, allow space on both.
• Use a fresh Steam depot without files from a different release. Never
  paste a completion line you received from somebody else.

PHASE 2 ROLLBACK

1. Close the game. Select Phase 2 Rollback, then Copy & open Steam.
   This copies one command. In the Steam Console tab press Ctrl+V and Enter.

   download_depot 1961460 1961461 6133874248792856680

   If Steam doesn't open, press Win+R and enter steam://open/console.

2. Wait for “Depot download complete”. Steam may not show progress in its
   Downloads page. Copy the entire English completion line, including the
   path and manifest number, and paste it in P2RT before closing Steam.
   You can leave this blank if Steam cached the exact manifest.

3. Choose Steam > Exit. Click Install Phase 2 and confirm the backup paths.
   Keep Steam closed until P2RT finishes. Reopen Steam to launch the game.
   A previously cached Phase 2 build can be switched back in directly.

P2RT checks the game structure, executables, main data file and signs of
a mixed build. With a cached manifest it matches sizes and SHA-1 hashes.
If filenames are encrypted, matching uses the complete set of sizes and
hashes. Without a manifest it checks the Steam completion line, path,
manifest ID and file count when present. That path cannot independently
authenticate the files. Get the download from your own Steam client.

The entire installed folder is moved to Original before Phase 2 takes
its place. On the same drive, the depot moves out of steamapps\content.
Across drives, a staged copy is used and the download stays where it was.
Steam's per-game update preference changes to “Only update when launched”.
This defers background downloads. Launching, manually updating or verifying
the game in Steam can still replace the rollback. Older game builds may
contain security issues. No game content is included.

RESTORE BACKUP

Close the game and choose Steam > Exit.

• Restore Game Files returns the original installation and previous
  Steam update preference. It parks the replaced build in Phase2.
  Local saves and settings are left as they are.
• Restore Game User Files replaces the current Windows profile's Saved
  folder with the selected timestamped snapshot. P2RT first saves the
  current player files. The installed game version stays in place.
  This includes local settings, save slots and logs. It does not restore
  Steam Cloud, account inventory or server-side progress.

PROJECT PLAYTIME EDITOR

Close the game and Steam. Open the editor and choose an INI file. Pick a
setting and edit its value, or use Full INI to edit the text directly.
Apply writes the selected file. Save before switching files. P2RT backs
up your player folder before editing. It reuses an intact backup only
when the data still matches. Your local edits may be overwritten by the
game or Steam Cloud.

Add wheel down + Space puts the historical Jump bindings into Input.ini.
It leaves custom mappings alone and reports conflicting assignments.
Click Apply to write the change. If Input.ini is blank, change one key
binding in the game, apply it, exit the game and Steam, then try again.

BACKUPS AND RECOVERY

Game backups sit beside common in the selected Steam library.
  steamapps\ProjectPlaytime-Rollback-1961460\Original
  steamapps\ProjectPlaytime-Rollback-1961460\Phase2
  steamapps\ProjectPlaytime-Rollback-1961460\switch.json
  steamapps\ProjectPlaytime-Rollback-1961460\steam-update-policy.acf.bak

Player backups are separate for each Windows user.
  %LOCALAPPDATA%\MPGA\P2RT\1961460\Backups\<timestamp>\locations.json
  %LOCALAPPDATA%\MPGA\P2RT\1961460\Backups\<timestamp>\Saved
Original player location
  %LOCALAPPDATA%\Playtime_Multiplayer\Saved

These files may include Steam account identifiers and private settings.
Keep them private. Older player snapshots remain until you remove them.
Restore the original before uninstalling, moving or verifying the game.
Keep the game on its original drive until the process is complete.

If interrupted, leave Steam closed. Reopen P2RT and choose Restore Backup
then Restore Game Files. If the Steam preference needs recovery, retry the
same action. If P2RT reports damaged metadata, keep all folders. With Steam
closed, first move any live game folder somewhere safe, then move Original
back to steamapps\common using the exact installdir name recorded in
appmanifest_1961460.acf. Never merge two versions or overwrite a backup.
If Steam replaced the cached build, restore the original first, move the
Phase2 folder aside, then reopen P2RT to use a clean download.

This utility has no affiliation with Mob Entertainment or Valve.
See THIRD-PARTY.txt for the runtime and library notices.
