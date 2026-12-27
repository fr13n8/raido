<div align="center">

# <img align="center" src="./doc/raido.png" width="25%">

</div>

<h3 align="center">
  Raido is a reverse proxy for accessing private networks over QUIC or TCP.
</h3>

<p align="center">
  <a href="https://fr13n8.github.io/blog/"><img src="https://img.shields.io/badge/made%20by-fr13n8-blue.svg" /></a>
  <img src="https://img.shields.io/badge/go%20version-%3E=1.27.5-61CFDD.svg" />
  <img src="https://goreportcard.com/badge/github.com/fr13n8/raido" />
</p>

<div align="center">
  <img width="100%" src="./doc/diagram.svg" />
</div>

Run the Raido service and proxy on your Linux machine. The agent connects to the proxy from the remote host. Once you start a tunnel, your applications can reach the networks you select and services on the agent’s localhost.

## Features

- TCP and UDP traffic over IPv4 and IPv6
- QUIC by default, with TLS over TCP as an alternative
- Automatic TUN interface management
- Multiple agents, custom routes, and tunnel lifecycle controls
- Self-signed certificates with fingerprint verification

## Requirements

- **Proxy** — Linux with access to `/dev/net/tun` and network administration privileges.
- **Agent** — Network access to the proxy on UDP port `8787` by default. For TCP, use `--proxy-protocol tcp` on the proxy and `-tp tcp` on the agent.

> [!WARNING]
> Anyone who can reach the proxy can register an agent by default. Restrict access to trusted hosts. To require a shared secret, set `RAIDO_AGENT_TOKEN_FILE` for both the service and the agent. Each file must be readable only by its owner and contain the same token generated with `openssl rand -hex 32`.

## Quick Start

### Start the Raido service

On the proxy host, run the service in the foreground.

```sh
sudo raido service run
```

<img width="800" alt="Running the Raido service in the foreground" src="./doc/run.gif">

Alternatively, install and start it as a system service.

```sh
sudo raido service install
sudo raido service start
sudo raido service status
```

<img width="800" alt="Installing and starting the Raido service" src="./doc/service.gif">

### Start the proxy

In another terminal on the proxy host, run the following command.

```sh
sudo raido proxy start
```

<img width="800" alt="Starting the proxy and displaying its certificate fingerprint" src="./doc/proxy.gif">

### Connect the agent

On the remote host, replace `10.1.0.2` with the proxy’s address and `CERT_HASH` with the certificate fingerprint printed by the proxy. Share the fingerprint over a trusted channel.

```sh
agent -pa 10.1.0.2:8787 -ch CERT_HASH
```

<img width="800" alt="Connecting the agent to the proxy" src="./doc/agent.gif">

### Start a tunnel

On the proxy host, list connected agents and review their advertised routes.

```sh
sudo raido agent list
```

<img width="800" alt="Listing agents and inspecting one by its ID prefix" src="./doc/agent_list.gif">

Replace `AGENT_ID` with the full ID or a unique prefix from the list. To select specific destinations, add `--routes 10.2.0.4/32` to the start command.

```sh
sudo raido tunnel start AGENT_ID
sudo raido tunnel list
```

<img width="800" alt="Starting a tunnel for 10.2.0.4/32 and checking its status" src="./doc/tunnel.gif">

By default, Raido uses the advertised routes except those that include the agent’s connection address. You can now access the listed destinations from the proxy host.

<img width="800" alt="Reaching the private HTTP server before and after stopping and starting the tunnel" src="./doc/result.gif">

### Manage a tunnel

These examples use the agent ID prefix `RSYYWZ` from the recording.

```sh
sudo raido proxy status
sudo raido agent inspect RSYYWZ
sudo raido tunnel inspect RSYYWZ
sudo raido tunnel route list RSYYWZ
sudo raido tunnel route add RSYYWZ 10.3.0.0/24
sudo raido tunnel route remove RSYYWZ 10.3.0.0/24
```

`tunnel stop` stops forwarding and keeps the configuration for the current agent session. You can edit routes while stopped. Use `tunnel start` to resume or `tunnel restart` to stop and start in one command.

```sh
sudo raido tunnel stop RSYYWZ
sudo raido tunnel start RSYYWZ
sudo raido tunnel restart RSYYWZ
```

<img width="800" alt="Adding and removing a route, then checking the remaining routes after restart" src="./doc/manage.gif">

`sudo raido tunnel remove RSYYWZ` deletes the tunnel and its routes. The agent stays connected. Use `sudo raido agent remove RSYYWZ` to disconnect it and remove its tunnel.

## Loopback routing

Each tunnel has a loopback address in `240.0.0.0/4`. Use the address shown by `sudo raido tunnel list` to reach services listening on the agent’s `127.0.0.1`.

For example, start an HTTP server on the agent.

```sh
python3 -m http.server 8080 --bind 127.0.0.1
```

<img width="800" alt="Starting a local HTTP server on the agent" src="./doc/loopback_remote.gif">

If the tunnel’s loopback address is `240.1.0.0`, run this on the proxy host.

```sh
curl http://240.1.0.0:8080/
```

<img width="800" alt="Accessing the agent’s HTTP server from the proxy host" src="./doc/loopback_user.gif">

## Try Raido with Docker Compose

On a Linux host with Docker Compose and `/dev/net/tun`, run `make compose-test` from the repository root to start a local tunnel and test it with HTTP and iperf3. Run `docker compose down` when finished.
