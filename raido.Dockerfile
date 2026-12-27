FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN make raido OUTPUT=/out/raido && make agent OUTPUT=/out/agent

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates curl iproute2 iperf3 python3 && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/ /usr/local/bin/
COPY examples/compose/user.sh /opt/raido-lab/user.sh
WORKDIR /srv
RUN echo "Raido private test target" > index.html
CMD ["python3", "-m", "http.server", "--bind", "::", "80"]
