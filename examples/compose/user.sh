#!/bin/sh
set -eu

# Keep the token and the public fingerprint on the lab credentials volume.
umask 077
if [ ! -s "$RAIDO_AGENT_TOKEN_FILE" ]; then
    python3 -c 'import secrets; print(secrets.token_hex(32))' > /lab/token.tmp
    mv /lab/token.tmp "$RAIDO_AGENT_TOKEN_FILE"
fi
rm -f /lab/proxy.sha256

rpc() {
    curl --silent --show-error --fail-with-body --max-time 6 --noproxy '*' \
        --http2-prior-knowledge --unix-socket /var/run/raido.sock \
        --json "$2" "http://localhost/service.RaidoService/$1"
}

setup_tunnel() {
    # Poll the socket before issuing the single state-changing ProxyStart RPC.
    until raido agent list >/dev/null 2>&1; do sleep 1; done
    response=$(rpc ProxyStart "{\"proxyAddress\":\"10.1.0.2:8787\",\"transportProtocol\":\"$LAB_TRANSPORT\"}")
    printf '%s' "$response" | python3 -c '
import base64, json, sys
fingerprint = base64.b64decode(json.load(sys.stdin)["certHash"], validate=True)
print(fingerprint.hex())
' > /lab/pin.tmp
    mv /lab/pin.tmp /lab/proxy.sha256

    started_agent=""
    while :; do
        if ! ip -4 route get 10.2.0.4 | grep -Eq ' dev raido[0-9]+ '; then
            agents=$(rpc AgentList '{}')
            agent_id=$(printf '%s' "$agents" | python3 -c '
import json, sys
for agent_id, agent in json.load(sys.stdin).get("agents", {}).items():
    if agent["name"].endswith("@raido-lab-agent"):
        print(agent_id)
        break
')
            # Bootstrap once per session so manual pause, stop and route edits stick.
            if [ -n "$agent_id" ] && [ "$agent_id" != "$started_agent" ]; then
                raido tunnel start --agent-id "$agent_id" --routes 10.2.0.4/32
                started_agent=$agent_id
            fi
        fi
        sleep 2
    done
}

# The service receives Docker's stop signal directly. Surface setup failures
# by stopping it too, so Compose cannot report a successful startup.
service_pid=$$
( trap 'kill -TERM "$service_pid" 2>/dev/null || true' EXIT; setup_tunnel ) &
exec raido service run --log-file console
