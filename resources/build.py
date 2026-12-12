"""Regenerate the original icon and Windows x64 resources.

From the project root, run: python3 resources/build.py
Requires Python 3.9+ and llvm-windres with clang and rsvg-convert on PATH. No game assets used.
"""

from pathlib import Path
import struct
import subprocess
import tempfile



HERE = Path(__file__).resolve().parent
SIZES = (16, 20, 24, 32, 40, 48, 64, 96, 128, 256)
def draw(size):
    return subprocess.check_output(["rsvg-convert","-w",str(size),"-h",str(size),str(HERE / "mark.svg")])


def icon():
    directory = bytearray(struct.pack("<HHH", 0, 1, len(SIZES)))
    images = bytearray()
    for size in SIZES:
        data = draw(size)
        offset = 6 + len(SIZES) * 16 + len(images)
        # The ICO directory stores a 256-pixel dimension as zero.
        directory.extend(struct.pack("<BBBBHHII", size % 256, size % 256, 0, 0, 1, 32, len(data), offset))
        images.extend(data)
    return directory + images


def main():
    (HERE / "p2r.ico").write_bytes(icon())
    with tempfile.TemporaryDirectory() as tmp:
        obj = Path(tmp) / "resources.o"
        subprocess.run(["llvm-windres", "--target=pe-x86-64", "--input-format=rc",
                        "--output-format=coff", "-i", "app.rc", "-o", str(obj)],
                       cwd=HERE, check=True)
        data = bytearray(obj.read_bytes())
        if data[:2] != b"\x64\x86":
            raise ValueError("Expected an AMD64 COFF object")
        data[4:8] = bytes(4)  # Ignore the build time in the COFF header.
        (HERE.parent / "resources_windows_amd64.syso").write_bytes(data)


if __name__ == "__main__":
    main()
