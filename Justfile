gen:
    go run sigs.k8s.io/controller-tools/cmd/controller-gen@latest \
        object crd paths=./api/... output:crd:artifacts:config=config/crd

build:
    mkdir -p bin
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bin/kalp ./cmd/kalp
