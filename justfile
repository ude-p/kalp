gen:
    go run sigs.k8s.io/controller-tools/cmd/controller-gen@latest \
        object crd paths=./api/... output:crd:artifacts:config=config/crd
    go run sigs.k8s.io/controller-tools/cmd/controller-gen@latest \
        rbac:roleName=kalp paths=./internal/controller/... output:rbac:artifacts:config=config/rbac
