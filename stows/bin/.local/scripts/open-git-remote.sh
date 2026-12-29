#!/usr/bin/env bash

if ! git rev-parse --git-dir >/dev/null 2>&1; then
    echo "Not a git repository"
    exit 1
fi

if ! url=$(git remote get-url origin 2>/dev/null); then
    echo "No remote named origin"
    exit 1
fi

# if [[ $url =~ git@github.com ]]; then
#     url=$(echo $url | sed 's/git@git.com:/https:\/\/github.com\//')
# elif [[ $url =~ git@gitlab.com ]]; then
#     url=$(echo $url | sed 's/git@gitlab.com:/https:\/\/gitlab.com\//')
# fi

# ssh://[user@]host[:port]/path and [user@]host:path -> https://host/path
url=$(echo "$url" | sed -E \
    -e 's#^(git\+)?ssh://([^@/]+@)?([^:/]+)(:[0-9]+)?/#https://\3/#' \
    -e 's#^[^@/:]+@([^:/]+):#https://\1/#' \
    -e 's#\.git$##')

# NOTE: Chromium browsers log harmless zygote errors after the prompt is back
if ! sensible-browser "$url" >/dev/null 2>&1; then
    echo "Could not open $url in a browser"
    exit 1
fi
