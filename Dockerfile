# Client build
FROM node:24-alpine AS client
WORKDIR /src
COPY client/package.json client/yarn.lock ./
RUN yarn install --frozen-lockfile
COPY client .
RUN yarn build

# Server build. Pure Go, so the binary needs nothing from the final image.
FROM golang:1.27-alpine AS server
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /scorebug . \
	&& mkdir /data

# No shell and no package manager, and it runs as an ordinary user (65532).
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /scorebug /scorebug
COPY --from=server --chown=65532:65532 /data /data
COPY --from=client /src/dist /app/client
EXPOSE 8080
VOLUME /data
ENTRYPOINT ["/scorebug"]
CMD ["serve"]
