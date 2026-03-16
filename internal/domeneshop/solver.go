package domeneshop

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/cert-manager/cert-manager/pkg/acme/webhook"
	acme "github.com/cert-manager/cert-manager/pkg/acme/webhook/apis/acme/v1alpha1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

var _ webhook.Solver = (*Solver)(nil)

type Solver struct {
	Kube *kubernetes.Clientset

	ctx context.Context
}

type APISecretRef struct {
	Name string `json:"name"`
}

type SolverConfig struct {
	APISecretRef APISecretRef `json:"apiSecretRef"`
}

func (c *Solver) LoadConfig(cfg *apiextensionsv1.JSON) (SolverConfig, error) {
	log.Printf("loading config: %#v", string(cfg.Raw))
	var config SolverConfig
	if err := json.Unmarshal(cfg.Raw, &config); err != nil {
		return SolverConfig{}, fmt.Errorf("unmarshalling config: %w", err)
	}

	return config, nil
}

func (c *Solver) ClientFromChallenge(ch *acme.ChallengeRequest) (*Client, error) {
	cfg, err := c.LoadConfig(ch.Config)
	if err != nil {
		return nil, fmt.Errorf("loading solver config: %w", err)
	}

	if cfg.APISecretRef.Name == "" {
		return nil, fmt.Errorf("no API secret provided for solver")
	}

	sec, err := c.Kube.CoreV1().Secrets(ch.ResourceNamespace).Get(c.ctx, cfg.APISecretRef.Name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("getting secret: %w", err)
	}

	token, secret := sec.Data["token"], sec.Data["secret"]

	if token == nil {
		return nil, fmt.Errorf("no token found in %q", sec.ObjectMeta.Name)
	}

	if secret == nil {
		return nil, fmt.Errorf("no secret found in %q", sec.ObjectMeta.Name)
	}

	client := NewClient(string(token), string(secret))
	return &client, nil

}

func (c *Solver) Name() string {
	return "domeneshop"
}

func (c *Solver) Present(ch *acme.ChallengeRequest) error {
	log.Printf("challenged: %#v", ch)
	client, err := c.ClientFromChallenge(ch)
	if err != nil {
		return fmt.Errorf("getting client from challenge: %w", err)
	}

	d, err := client.GetDomain(c.ctx, ch.ResolvedZone)
	if err != nil {
		return fmt.Errorf("get domain: %w", err)
	}

	host := strings.TrimSuffix(ch.ResolvedFQDN, "."+ch.ResolvedZone)
	records, err := client.ListTXT(c.ctx, d.ID, host)
	if err != nil {
		return fmt.Errorf("list TXT records: %w", err)
	}

	if slices.ContainsFunc(records, func(r Record) bool {
		return r.Host == host && r.Data == ch.Key
	}) {
		log.Printf("challenge %s already present", ch.Key)
		return nil
	}

	if err := client.SetTXT(c.ctx, d.ID, host, ch.Key); err != nil {
		return fmt.Errorf("set TXT record: %w", err)
	}

	return nil
}

func (c *Solver) CleanUp(ch *acme.ChallengeRequest) error {
	log.Printf("challenged: %#v", ch)
	client, err := c.ClientFromChallenge(ch)
	if err != nil {
		return fmt.Errorf("getting client from challenge: %w", err)
	}

	d, err := client.GetDomain(c.ctx, ch.ResolvedZone)
	if err != nil {
		return fmt.Errorf("get domain: %w", err)
	}

	host := strings.TrimSuffix(ch.ResolvedFQDN, "."+ch.ResolvedZone)
	records, err := client.ListTXT(c.ctx, d.ID, host)
	if err != nil {
		return fmt.Errorf("list TXT records: %w", err)
	}

	records = slices.DeleteFunc(records, func(r Record) bool {
		return !(r.Host == host && r.Data == ch.Key)
	})

	for _, record := range records {
		log.Printf("deleting TXT record %#v", record)
		if err := client.DeleteRecord(c.ctx, d.ID, record.ID); err != nil {
			return fmt.Errorf("delete record %d: %w", record.ID, err)
		}
	}

	return nil
}

func (c *Solver) Initialize(kubeClientConfig *rest.Config, stopCh <-chan struct{}) error {
	ctx := context.Background()
	ctx, ccl := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-stopCh
		ccl()
	}()
	c.ctx = ctx

	var err error
	c.Kube, err = kubernetes.NewForConfig(kubeClientConfig)
	if err != nil {
		return fmt.Errorf("creating kubernetes client: %w", err)
	}

	return nil
}
