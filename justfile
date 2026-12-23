gen:
    go run sigs.k8s.io/controller-tools/cmd/controller-gen@latest \
        object crd paths=./api/... output:crd:artifacts:config=config/crd
