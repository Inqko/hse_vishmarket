FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /service ./payments/cmd

FROM alpine:3.22
COPY --from=build /service /service
USER 65532
ENTRYPOINT ["/service"]
