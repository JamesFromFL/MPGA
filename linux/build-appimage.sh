#!/usr/bin/env bash
# Native x86-64 build. GTK 3 and its desktop integration come from the host.
set -euo pipefail
export LC_ALL=C
umask 022

fail() { printf 'P2RT build failed: %s\n' "$*" >&2; exit 1; }
[[ $(uname -sm) == 'Linux x86_64' ]] || fail 'Build on x86-64 Linux.'
pkg-config --exists gtk+-3.0 || fail 'Install the GTK 3 development files and pkg-config.'

# AppImage/type2-runtime fedfad51acc2860b2916a1eef32ba4a500ff31ef
# Use the exact release asset, never a mutable "continuous" download URL.
runtime_sha=617aa77314d57c8b8e4fae9c3f0b35af7b30d5529cb69e98f64f92510ed98a46
asset=https://api.github.com/repos/AppImage/type2-runtime/releases/assets/657374641
source_runtime=${P2RT_RUNTIME:-}
if [[ -n $source_runtime ]]; then
    [[ -f $source_runtime ]] || fail 'P2RT_RUNTIME must name an existing file.'
    source_runtime=$(realpath -e -- "$source_runtime")
fi
epoch=${SOURCE_DATE_EPOCH:-0}
[[ $epoch =~ ^[0-9]{1,10}$ ]] && (( 10#$epoch <= 4294967295 )) || fail 'Invalid SOURCE_DATE_EPOCH.'
epoch=$((10#$epoch))

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
mkdir -p downloads
work=$(mktemp -d "$PWD/downloads/.p2rt-build.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
app=$work/P2RT.AppDir
image=$work/P2RT-x86_64.AppImage
runtime=$work/runtime
if [[ -n $source_runtime ]]; then
    cp -- "$source_runtime" "$runtime"
else
    curl --disable --fail --silent --show-error --location --retry 2 \
        --proto '=https' --proto-redir '=https' -H 'Accept: application/octet-stream' \
        --output "$runtime" "$asset"
fi
( cd "$work" && printf '%s  runtime\n' "$runtime_sha" | sha256sum --check --status ) ||
    fail 'The supplied AppImage runtime does not match the pinned SHA-256 digest.'

# A type 2 runtime ends at its ELF section table. Verify this without
# executing the downloaded runtime or requiring a FUSE mount.
[[ $(od -An -tx1 -j8 -N3 "$runtime" | tr -d ' ') == 414902 ]] || fail 'Missing AppImage type 2 signature.'
shoff=$(od -An -tu8 -j40 -N8 "$runtime")
read -r shsize shcount < <(od -An -tu2 -j58 -N4 "$runtime")
offset=$((shoff + shsize * shcount))
[[ $offset == "$(stat -c %s "$runtime")" ]] || fail 'Invalid runtime payload offset.'

install -d "$app/usr/bin"
GOOS=linux GOARCH=amd64 GOAMD64=v1 CGO_ENABLED=1 go build -trimpath -buildvcs=false \
    -ldflags='-s -w' -o "$app/usr/bin/p2rt" .
install -m755 linux/AppRun "$app/AppRun"
install -Dm644 linux/p2rt.desktop "$app/usr/share/applications/p2rt.desktop"
install -Dm644 docs/media/icon.png "$app/usr/share/icons/hicolor/256x256/apps/p2rt.png"
install -Dm644 -t "$app/usr/share/doc/p2rt" THIRD-PARTY.txt linux/AppImage-LICENSE.txt
ln -s usr/share/applications/p2rt.desktop "$app/p2rt.desktop"
ln -s usr/share/icons/hicolor/256x256/apps/p2rt.png "$app/p2rt.png"
ln -s p2rt.png "$app/.DirIcon"

# Fixed timestamps, ownership, compression order and permissions. Older
# squashfs-tools call -inode-time by its original name, -all-time.
env -u SOURCE_DATE_EPOCH mksquashfs "$app" "$work/payload" \
    -noappend -no-xattrs -all-root -comp zstd -processors 1 -b 128K \
    -mkfs-time "$epoch" -all-time "$epoch" -no-progress -quiet
cat "$runtime" "$work/payload" > "$image"
[[ $(od -An -tx1 -j"$offset" -N4 "$image" | tr -d ' ') == 68737173 ]] || fail 'Missing SquashFS header.'
unsquashfs -o "$offset" -processors 1 -cat "$image" usr/bin/p2rt | cmp - "$app/usr/bin/p2rt" ||
    fail 'The packaged program did not round-trip correctly.'

# Keep the previous download intact until the replacement passes verification.
chmod 755 "$image"
mv -fT -- "$image" downloads/P2RT-x86_64.AppImage
sha256sum downloads/P2RT-x86_64.AppImage
