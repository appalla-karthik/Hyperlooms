# Test-only transport image. It carries no CA, client key, workload, or GPU runtime.
FROM scratch
COPY --chmod=0555 hyperlooms-agent /agent
ENTRYPOINT ["/agent"]
