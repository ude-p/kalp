package handlers

import (
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ude-p/kalp/internal/keyring"
	"github.com/ude-p/kalp/internal/loki"
)

type Handler struct {
	client  client.Client
	reader  client.Reader
	keyring *keyring.Store
	loki    *loki.Client
}

func New(client client.Client, reader client.Reader, lokiClient *loki.Client) *Handler {
	return &Handler{
		client:  client,
		reader:  reader,
		keyring: keyring.NewStore(client, reader),
		loki:    lokiClient,
	}
}
