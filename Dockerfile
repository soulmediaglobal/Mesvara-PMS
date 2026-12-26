# Dipakai Render untuk membangun versi online. Tampilannya sudah jadi di web/dist, jadi tidak butuh Node.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /mesvara-pms .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /mesvara-pms /mesvara-pms
ENV ONLINE=true
ENTRYPOINT ["/mesvara-pms"]
