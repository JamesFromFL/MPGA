"""Package Windows and Linux downloads and a self-contained checkout. No game files."""
import hashlib
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo


ROOT = Path(__file__).resolve().parent
DIST = ROOT / "dist"
DOWNLOADS = ROOT / "downloads"


def pack(out, paths, project=False):
    with ZipFile(out, "w") as z:
        for p in sorted(paths):
            if p.is_symlink() or not p.is_file() or not p.resolve().is_relative_to(ROOT):
                raise ValueError(f"Invalid package input {p}")
            name = "MPGA/" + p.relative_to(ROOT).as_posix() if project else p.name
            info = ZipInfo(name, date_time=(2026, 12, 10, 0, 0, 0))
            info.create_system = 3
            executable = p.suffix in {".exe", ".AppImage", ".sh"} or p.name == "AppRun"
            info.external_attr = (0o100755 if executable else 0o100644) << 16
            data = p.read_bytes()
            if not project and p.suffix == ".txt":
                data = data.replace(b"\r\n", b"\n").replace(b"\n", b"\r\n")
            z.writestr(info, data, compress_type=ZIP_DEFLATED, compresslevel=9)
    with ZipFile(out) as z:
        if z.testzip() or len(set(z.namelist())) != len(paths):
            raise RuntimeError("Archive validation failed")
    print(f"{out.name}   {out.stat().st_size:,} bytes")


def checksums(output, paths):
    output.write_text("".join(
        f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in paths
    ), encoding="ascii", newline="\n")


def main():
    app = DIST / "P2RT.exe"
    if not app.is_file() or app.read_bytes()[:2] != b"MZ":
        raise SystemExit("Build dist/P2RT.exe first. See BUILD.txt.")
    DOWNLOADS.mkdir(exist_ok=True)
    archive = DOWNLOADS / "P2RT-Windows-x64.zip"
    pack(archive, [app, ROOT / "README.txt", ROOT / "THIRD-PARTY.txt"])
    sums = DOWNLOADS / "SHA256SUMS.txt"
    linux = DOWNLOADS / "P2RT-x86_64.AppImage"
    if not linux.is_file() or linux.read_bytes()[8:11] != b"AI\x02" or not linux.stat().st_mode & 0o111:
        raise SystemExit("Build the Linux AppImage first. See BUILD.txt.")
    checksums(sums, [archive, linux])
    project = DIST / "MPGA-project.zip"
    paths = [ROOT / p for p in (
        ".gitignore", ".gitattributes", "go.mod", "go.sum", "BUILD.txt",
        "README.txt", "README.md", "THIRD-PARTY.txt", "package_release.py",
        "resources_windows_amd64.syso", "resources/app.manifest", "resources/app.rc",
        "resources/build.py", "resources/mark.svg", "resources/p2r.ico",
        "docs/media/banner.svg", "docs/media/quick-tour.gif", "docs/media/consent.png",
        "docs/media/editor.png", "docs/media/icon.png", "docs/media/main.png",
        "docs/media/rescan.png", "docs/media/restore.png", "docs/media/rollback.png",
        "docs/media/wheel-jump.png", "docs/media/linux.png", "docs/media/linux-editor.png",
        "linux/theme.css", "linux/AppImage-LICENSE.txt", "linux/p2rt.desktop",
        "linux/AppRun", "linux/build-appimage.sh", "ui_linux.c", "ui_linux.h",
    )]
    pack(project, paths + list(ROOT.glob("*.go")) + [archive, linux, sums], project=True)
    checksums(DIST / "SHA256SUMS.txt", [app, project])


if __name__ == "__main__":
    main()
