#!/bin/sh
set -eu

# All traffic control runs inside the proxy container.
proxy() { docker compose exec -T user "$@"; }
shaped=0
clear_delay() {
    if [ "$shaped" = 1 ]; then
        proxy tc qdisc del dev eth0 root handle 77:
        shaped=0
    fi
}
trap clear_delay EXIT
trap 'exit 1' INT TERM HUP

for loss in 0 1; do
    echo "100 Mbit/s, 80 ms added on proxy egress, $loss% configured loss"
    # Add fails if another root discipline is already installed.
    proxy tc qdisc add dev eth0 root handle 77: netem limit 5000 \
        delay 80ms loss "$loss%" rate 100mbit
    shaped=1
    # Establish a fresh session so the previous RTT and send window do not
    # affect this case. Both listeners serve one test and expire on failure.
    docker compose restart -t 3 server
    docker compose exec -T -d server timeout 90 iperf3 -s -1 -B 10.1.0.3 -p 5202
    docker compose exec -T -d server timeout 90 iperf3 -s -1 -B 127.0.0.1 -p 8080
    for i in $(seq 1 35); do
        if proxy ip route get 240.1.0.0 | grep -q ' dev raido'; then break; fi
        sleep 1
    done
    proxy ip route get 240.1.0.0 | grep ' dev raido'
    echo "Direct TCP to agent"
    proxy ip route get 10.1.0.3 | grep ' dev eth0 '
    proxy timeout 30 iperf3 -c 10.1.0.3 --bind-dev eth0 -p 5202 -O 3 -t 10 -f m
    echo "TCP to agent loopback through Raido"
    proxy timeout 30 iperf3 -c 240.1.0.0 -p 8080 -O 3 -t 10 -f m
    proxy tc -s qdisc show dev eth0
    clear_delay
done

# Leave the lab with a fresh session on the unmodified link.
docker compose restart -t 3 server
docker compose up -d --wait --wait-timeout 65
