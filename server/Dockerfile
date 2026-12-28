FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -tags timetzdata -trimpath -ldflags="-s -w" -o /out/app .

FROM alpine:3.24
WORKDIR /app
COPY --from=build /out/app ./app
COPY public ./public
RUN mkdir storage
ENV APP_NAME=Scritto APP_ENV=production APP_DEBUG=false SERVER_HOST=0.0.0.0 SERVER_PORT=8000 DATABASE_URL=sqlite:storage/scritto.sqlite
EXPOSE 8000
HEALTHCHECK CMD wget -q -O /dev/null http://127.0.0.1:8000/up || exit 1
CMD ["sh", "-c", "./app migrate --force && exec ./app"]
