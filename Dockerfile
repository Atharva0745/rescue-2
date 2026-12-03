FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY gateway ./gateway
RUN CGO_ENABLED=0 GOOS=linux go build -o /rescue-gateway ./gateway/cmd/rescue-gateway

FROM alpine:3.20
RUN addgroup -S rescue && adduser -S rescue -G rescue
USER rescue
COPY --from=build /rescue-gateway /rescue-gateway
EXPOSE 8080
ENTRYPOINT ["/rescue-gateway"]
