#!/usr/bin/env bash
# Builds the Windows package and the Claude skill on Linux.
# Needs: go, cmake, git, zip, python3 and mingw-w64 (posix threads).
set -euo pipefail

cd "$(dirname "$0")/.."
root=$PWD
whisper_version=v1.9.5
build=${BUILD_DIR:-$root/dist/build}
out=$root/dist
package=$build/discord-notetaker
rm -rf "$package" "$build/skill"
mkdir -p "$package/bin" "$build/skill/discord-notetaker/assets"

version=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
echo "Building the bot $version"
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc \
  go build -trimpath -ldflags "-w -s -X main.version=${version#v} -extldflags \"-static\"" \
  -o "$package/discord-notetaker.exe" ./cmd/discord-notetaker

echo "Building whisper.cpp $whisper_version"
if [ ! -d "$build/whisper.cpp" ]; then
  git -c advice.detachedHead=false clone --quiet --depth 1 --branch "$whisper_version" \
    https://github.com/ggml-org/whisper.cpp "$build/whisper.cpp"
  git -C "$build/whisper.cpp" apply "$root/patches/whisper-windows.patch"
fi
cmake -S "$build/whisper.cpp" -B "$build/whisper-build" \
  -DCMAKE_SYSTEM_NAME=Windows -DCMAKE_SYSTEM_PROCESSOR=AMD64 \
  -DCMAKE_C_COMPILER=x86_64-w64-mingw32-gcc-posix \
  -DCMAKE_CXX_COMPILER=x86_64-w64-mingw32-g++-posix \
  -DCMAKE_C_FLAGS=-D_WIN32_WINNT=0x0A00 -DCMAKE_CXX_FLAGS=-D_WIN32_WINNT=0x0A00 \
  -DCMAKE_EXE_LINKER_FLAGS="-static -s" -DCMAKE_BUILD_TYPE=Release \
  -DBUILD_SHARED_LIBS=OFF -DGGML_OPENMP=OFF -DGGML_NATIVE=OFF \
  -DGGML_AVX=ON -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON -DGGML_BMI2=ON \
  -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF >/dev/null
cmake --build "$build/whisper-build" --parallel "$(nproc)" --target whisper-cli >/dev/null
cp "$build/whisper-build/bin/whisper-cli.exe" "$package/bin/whisper.exe"

# Windows PowerShell and cmd expect Windows line endings
for file in setup.ps1 INSTALL.cmd; do
  sed 's/\r$//; s/$/\r/' "windows/$file" > "$package/$file"
done
cp LICENSE THIRD_PARTY_NOTICES.md "$package/"

# Binary distributions must carry the license texts of what is inside
mkdir -p "$package/licenses"
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/discord-notetaker | sort -u |
  while read -r module dir; do
    find "$dir" -maxdepth 1 -iname 'LICENSE*' -exec cp {} "$package/licenses/${module//\//_}.txt" \;
  done
cp "$(go list -m -f '{{.Dir}}' layeh.com/gopus)"/opus-*/COPYING "$package/licenses/opus.txt"
cp "$build/whisper.cpp/LICENSE" "$package/licenses/whisper.cpp.txt"
chmod -R u+w "$package/licenses"

echo "Packaging"
cp -r skill/. "$build/skill/discord-notetaker/"
cp -r "$package" "$build/skill/discord-notetaker/assets/"
rm -f "$out"/discord-notetaker-windows.zip "$out"/discord-notetaker.skill
(cd "$build" && zip -qr "$out/discord-notetaker-windows.zip" discord-notetaker)
(cd "$build/skill" && zip -qr "$out/discord-notetaker.skill" discord-notetaker)
(cd "$out" && sha256sum discord-notetaker-windows.zip discord-notetaker.skill > SHA256SUMS && cat SHA256SUMS)
