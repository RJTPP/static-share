#!/bin/sh
# Builds the two stylesheets with Tailwind's standalone program, which needs no Node. Run it after
# changing a page or a file in this folder, and commit the result. Add --check to only compare.
set -eu
cd "$(dirname "$0")/.."

version=v4.3.5
case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) name=macos-arm64 sum=f3f4f5d1727e2b693b8f1c9a1492b5dd87008c86ea286bee1589cb458e6235fc ;;
  Darwin-x86_64) name=macos-x64 sum=a63702686a3ed048b3135d84a73be49ea9d47f880c9b20e54b3ef60934ad8cdf ;;
  Linux-aarch64) name=linux-arm64 sum=ffcd0d21dbd7c605dc12743ff0c0b47debc963c86b399674084c1c8f2c96ecad ;;
  Linux-x86_64) name=linux-x64 sum=e47695cee3f0d90623a91f3939b08bdee610eb5ad99340adff9d4145b284d6cc ;;
  *) echo "Tailwind has no program for this computer." >&2; exit 1 ;;
esac

tool=.tools/tailwindcss-$version
if [ ! -x "$tool" ]; then
  mkdir -p .tools
  curl -fsSL -o "$tool.part" "https://github.com/tailwindlabs/tailwindcss/releases/download/$version/tailwindcss-$name"
  if [ "$(openssl dgst -sha256 -r "$tool.part" | cut -d' ' -f1)" != "$sum" ]; then
    rm "$tool.part"
    echo "The downloaded Tailwind program does not match its checksum." >&2
    exit 1
  fi
  chmod +x "$tool.part"
  mv "$tool.part" "$tool"
fi

status=0
build() {
  if [ "${check:-}" ]; then
    "$tool" -i "$1" -o .tools/check.css --minify 2>/dev/null
    cmp -s .tools/check.css "$2" || { echo "$2 is out of date; run styles/build.sh" >&2; status=1; }
  else
    "$tool" -i "$1" -o "$2" --minify
  fi
}
[ "${1:-}" = --check ] && check=1
build styles/app.css internal/admin/static/app.css
build styles/visitor.css internal/web/visitor.css
exit $status
