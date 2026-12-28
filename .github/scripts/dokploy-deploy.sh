#!/usr/bin/env bash
# Deploys IMAGE to a Dokploy application and fails unless that image ends up running and healthy:
# Dokploy only queues a deployment, so this waits for it, then checks the container itself.
set -euo pipefail

: "${DOKPLOY_URL:?}" "${DOKPLOY_API_KEY:?}" "${APPLICATION_ID:?}" "${IMAGE:?}"
TIMEOUT=${DEPLOY_TIMEOUT:-900}
deadline=$((SECONDS + TIMEOUT))

api() {
    local path=$1
    shift
    curl -fsS --retry 3 --max-time 30 \
        -H "x-api-key: $DOKPLOY_API_KEY" -H "Content-Type: application/json" \
        "$@" "$DOKPLOY_URL/api/$path"
}

get() {
    local path=$1 input=$2
    api "$path" -G --data-urlencode "$input"
}

wait_or_fail() {
    if ((SECONDS >= deadline)); then
        echo "::error::Timed out after ${TIMEOUT}s: $1"
        exit 1
    fi
    sleep 5
}

# A unique marker finds this run's deployment among the application's others.
marker="github:${GITHUB_RUN_ID:-local}-${GITHUB_RUN_ATTEMPT:-0}"

api application.update -X POST \
    -d "$(jq -n --arg id "$APPLICATION_ID" --arg image "$IMAGE" '{applicationId: $id, dockerImage: $image}')" >/dev/null
api application.deploy -X POST \
    -d "$(jq -n --arg id "$APPLICATION_ID" --arg title "${DEPLOY_TITLE:-Deploy $IMAGE}" --arg marker "$marker" \
        '{applicationId: $id, title: $title, description: $marker}')" >/dev/null
echo "Queued deployment of $IMAGE"

while :; do
    deployment=$(get deployment.all "applicationId=$APPLICATION_ID" |
        jq -c --arg marker "$marker" 'map(select(.description == $marker)) | first')
    status=$(jq -r '.status // "queued"' <<<"$deployment")
    case $status in
    done) break ;;
    error)
        echo "::error::Dokploy deployment failed: $(jq -r '.errorMessage // "see its log in Dokploy"' <<<"$deployment")"
        exit 1
        ;;
    esac
    wait_or_fail "the Dokploy deployment is still $status"
done
echo "Dokploy finished the deployment"

app_name=$(get application.one "applicationId=$APPLICATION_ID" | jq -r .appName)
while :; do
    health=missing
    for id in $(get docker.getContainersByAppNameMatch "appName=$app_name" |
        jq -r '.[] | select(.state == "running") | .containerId'); do
        config=$(get docker.getConfig "containerId=$id")
        # Swarm may pin the tag to a digest (`image:tag@sha256:...`).
        if jq -e --arg image "$IMAGE" '.Config.Image | startswith($image)' <<<"$config" >/dev/null; then
            health=$(jq -r '.State.Health.Status // "none"' <<<"$config")
            break
        fi
    done
    case $health in
    healthy) break ;;
    unhealthy)
        echo "::error::$IMAGE is running but its health check fails"
        exit 1
        ;;
    esac
    wait_or_fail "no healthy container runs $IMAGE (status: $health)"
done
echo "$IMAGE is running and healthy"

if [[ -n ${HEALTH_URL:-} ]]; then
    until curl -fsS -o /dev/null --max-time 10 "$HEALTH_URL"; do
        wait_or_fail "$HEALTH_URL does not respond"
    done
    echo "$HEALTH_URL responds"
fi
