FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod ./
COPY *.go ./

RUN go test ./...
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/linear-discord-bridge .

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app

COPY --from=build /out/linear-discord-bridge /app/linear-discord-bridge
COPY index.html /app/index.html

EXPOSE 3000

ENV HOST=0.0.0.0
ENV PORT=3000

CMD ["/app/linear-discord-bridge"]
