FROM alpine AS binary-selector
COPY dist/gostc-open_linux_amd64_v1/review /binary/review-amd64
COPY dist/gostc-open_linux_arm64_v8.0/review /binary/review-arm64

ARG TARGETPLATFORM
RUN mkdir /app && if [ "$TARGETPLATFORM" = "linux/amd64" ]; then \
        cp /binary/review-amd64 /app/review; \
    elif [ "$TARGETPLATFORM" = "linux/arm64" ]; then \
        cp /binary/review-arm64 /app/review; \
    else \
        echo "Unsupported architecture: $TARGETPLATFORM" && exit 1; \
    fi

FROM alpine
COPY --from=binary-selector /app/review /app/review
WORKDIR /app/
ENTRYPOINT ["./review"]
