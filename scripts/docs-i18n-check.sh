#!/bin/sh
# Report translated pages that are missing or older than their English source.
# This advisory check always exits successfully.
set -u

cd "$(dirname "$0")/.." || exit 0
pages='index.md what-is-hive.md get-started.md day-to-day.md messages.md queen-watch.md when-things-go-wrong.md cost-and-quota.md glossary.md'
locales='vi es fr ja de ko zh pt-br'

for locale in $locales; do
  for page in $pages; do
    translated="docs/$locale/$page"
    source="docs/$page"
    if [ ! -f "$translated" ]; then
      printf 'missing: %s\n' "$translated"
      continue
    fi

    source_time=$(git log -1 --format=%ct -- "$source" 2>/dev/null || true)
    translated_time=$(git log -1 --format=%ct -- "$translated" 2>/dev/null || true)
    case "$source_time:$translated_time" in
      :*|*:|*[!0-9:]*)
        printf 'stale: %s (commit time unavailable)\n' "$translated"
        ;;
      *)
        if [ "$translated_time" -lt "$source_time" ]; then
          printf 'stale: %s (older than %s)\n' "$translated" "$source"
        fi
        ;;
    esac
  done
done

exit 0
