FROM alpine:3.23
ARG TARGETARCH
COPY --chmod=755 build/ts-plug-linux-${TARGETARCH} /usr/local/bin/ts-plug
ENTRYPOINT ["ts-plug"]
CMD ["help"]
