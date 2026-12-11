FROM debian:bookworm-slim

ARG AP_VERSION=0.6.8
ARG AP_SHA256=c7ac311d8fe9c4d9c933f64be2c0b8742621e3e96b43697173157d1225017270
ARG ZNX_VERSION=v0.33.0
ARG ZNX_SHA256=e57ff2e761db925af0d0800510d5d5569383b05f8c75ef354ec7bca04b658220

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --create-home --uid 1000 ap

RUN curl -fsSL -o /tmp/ap.tgz \
        "https://github.com/ArchipelagoMW/Archipelago/releases/download/${AP_VERSION}/Archipelago_${AP_VERSION}_linux-x86_64.tar.gz" \
    && echo "${AP_SHA256}  /tmp/ap.tgz" | sha256sum -c - \
    && tar xzf /tmp/ap.tgz -C /opt && rm /tmp/ap.tgz \
    && mkdir -p /opt/Archipelago/custom_worlds \
    && curl -fsSL -o /opt/Archipelago/custom_worlds/znx.apworld \
        "https://github.com/TurtIeSocks/zootr-nx/releases/download/${ZNX_VERSION}/znx.apworld" \
    && echo "${ZNX_SHA256}  /opt/Archipelago/custom_worlds/znx.apworld" | sha256sum -c - \
    && chown -R ap:ap /opt/Archipelago

COPY --chmod=755 run.sh /usr/local/bin/run.sh

ENV ZNX_VERSION=${ZNX_VERSION}
USER ap
WORKDIR /opt/Archipelago
ENTRYPOINT ["run.sh"]
