#!/usr/bin/env bash

tag=$1

remote_url=$(git remote get-url origin)

if [[ $remote_url =~ ^(https?|ssh)://[^/]*/(.*)(\.git)?$ ]]; then
    location=${BASH_REMATCH[2]%.git}

    full_location="registry.falcongames.com/$location:$tag"
    echo "Building $full_location"

    # Expose the host's local Maven repository as a named build context so Dockerfiles can
    # seed artifacts that are not resolvable from a clean container (e.g. local SNAPSHOTs).
    # Ignored by Dockerfiles that never reference `from=m2`.
    build_args=()
    if [[ -d "$HOME/.m2/repository" ]]; then
        build_args+=(--build-context "m2=$HOME/.m2/repository")
    fi

    sudo docker build "${build_args[@]}" -t $full_location .
    sudo docker push $full_location
else
    echo "Could not determine remote name from $remote_url"
fi
