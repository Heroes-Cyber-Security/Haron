# syntax=docker/dockerfile:1

# Foundry publishes forge as a single binary. Copying it out of the upstream
# image pins the version to the foundry revision the orchestrator links against
# (1.9.0) and skips the anvil, cast and chisel binaries foundryup also fetches.
FROM ghcr.io/foundry-rs/foundry:v1.9.0 AS foundry

# uv resolves and installs the challenge requirements. Copying the static binary
# out of the upstream image avoids a Rust build and pins the resolver version.
FROM ghcr.io/astral-sh/uv:0.13.1 AS uv

# forge ships with symbols. Stripping it saves about 18 MB in the final image.
FROM debian:12-slim AS forge

RUN apt-get update && apt-get install -y --no-install-recommends binutils \
    && rm -rf /var/lib/apt/lists/*

COPY --from=foundry /usr/local/bin/forge /forge
RUN strip --strip-all /forge -o /forge-stripped \
    && chmod 0755 /forge-stripped

FROM python:3.14-slim-bookworm

ENV PYTHONUNBUFFERED=1 \
    UV_LINK_MODE=copy

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        git \
    && rm -rf /var/lib/apt/lists/*

RUN useradd -ms /bin/bash ctf

# Challenges resolve forge at this exact path. `forge install` shells out to git
# for the dependency clone, and `forge build` fetches solc on first use, so both
# binaries and ca-certificates are runtime requirements rather than build ones.
COPY --from=forge --chown=ctf:ctf /forge-stripped /home/ctf/.foundry/bin/forge
COPY --from=uv --chown=ctf:ctf /uv /usr/local/bin/uv

WORKDIR /home/ctf

COPY src/requirements.txt /home/ctf/requirements.txt
RUN uv pip install --system -r /home/ctf/requirements.txt

COPY src/ /home/ctf/

USER ctf

ENTRYPOINT [ "python", "app.py" ]