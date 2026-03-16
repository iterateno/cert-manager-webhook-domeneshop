package main

import (
	"os"

	"github.com/cert-manager/cert-manager/pkg/acme/webhook/cmd"
	"github.com/iterateno/cert-manager-webhook-domeneshop/internal/domeneshop"
)

var (
	GroupName = os.Getenv("GROUP_NAME")
)

func main() {
	if GroupName == "" {
		panic("GROUP_NAME must be specified")
	}

	solver := &domeneshop.Solver{}

	cmd.RunWebhookServer(GroupName,
		solver,
	)
}
