# Generate the OpenAPI spec from the handler annotations at build time,
# so the published docs always match the code being built.
FROM golang:1.26-alpine AS gen

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Parse from the repo root so types in pkg/ (e.g. typicalapi) are found.
RUN go run github.com/swaggo/swag/v2/cmd/swag@v2.0.0-rc5 init --v3.1 -g cmd/public/main.go -o /out --ot json,yaml

FROM scalarapi/api-reference:latest

COPY --from=gen /out /docs
