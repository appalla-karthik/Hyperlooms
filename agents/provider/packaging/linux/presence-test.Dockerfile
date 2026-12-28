# The native GPU loader needs glibc even with CGO disabled. No provider
# credentials, workload or GPU drivers are baked into this transport test.
FROM gcr.io/distroless/base-debian12:nonroot
COPY --chmod=0555 hyperlooms-agent /agent
ENTRYPOINT ["/agent"]
