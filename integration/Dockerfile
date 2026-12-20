FROM golang:1.25-alpine
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
CMD ["go","test","-count=1","-timeout=90s","-v","./..."]
