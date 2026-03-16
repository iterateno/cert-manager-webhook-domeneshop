# cert-manager DNS01 webhook implementation for Domeneshop

Implementation of a cert-manager [DNS01 webhook solver][cert-solver-doc] for [Domeneshop](https://domeneshop.no).
Based on the [`webhook-example`](https://github.com/cert-manager/webhook-example/) code.

[cert-solver-doc]: https://cert-manager.io/docs/configuration/acme/dns01/webhook/

## Limitations and issues

- The resolver doesn't attempt to find a suitable domain, it uses the `ResolvedZone` in the [`acme.ChallengeRequest`][challenge-request].
  This might cause the resolver to look up subdomains with Domeneshop, which doesn't really work.

  For example, if a `foo.bar.baz.example.org` certificate is requested, the `ResolvedZone` might be `bar.baz.example.org`, not `example.org`, and the Domeneshop API will not return any valid domains.

  Set `selector.dnsZones` in your `Issuer` config to specify the zone. See below.
- The built-in test suite is currently not working. Use `go test ./internal/...` to test the remaining code.

[challenge-request]: https://pkg.go.dev/github.com/cert-manager/cert-manager@v1.20.0/pkg/acme/webhook/apis/acme/v1alpha1#ChallengeRequest

## Usage

Install the webhook using the chart in `./deploy/cert-manager-webhook-domeneshop`.

The webhook needs to access credentials for [Domeneshop's API](https://api.domeneshop.no/docs/#section/Authentication).
These credentials must be located in either the cluster resource namespace (typically `cert-manager`) for `ClusterIssuer`, or the same namespace as the `Issuer`.
Remember to grant the service account running the webhook read access to this secret.

Example `ClusterIssuer`:

```yaml
kind: ClusterIssuer
apiVersion: cert-manager.io/v1
metadata:
  name: domeneshop
  namespace: cert-manager
spec:
  acme:
    # ...
    solvers:
      - dns01:
          webhook:
            groupName: cert-manager-webhook-domeneshop.iterate.no
            solverName: domeneshop
            config:
              apiSecretRef:
                name: domeneshop-credentials
        selector:
          dnsZones:
            - 'mytld.no'
```

## Contributing

### Running the test suite

- [ ] Understand how this test suite works.  

All DNS providers **must** run the DNS01 provider conformance testing suite,
else they will have undetermined behaviour when used with cert-manager.

**It is essential that you configure and run the test suite when creating a
DNS01 webhook.**

An example Go test file has been provided
in [main_test.go](https://github.com/iterateno/cert-manager-webhook-domeneshop/blob/master/main_test.go).

You can run the test suite with:

```bash
$ TEST_ZONE_NAME=example.com. make test
```

The example file has a number of areas you must fill in and replace with your
own options in order for tests to pass.

### Running integration tests with the Domeneshop provider

Carefully set the following environment variables:

| Name                               | Description                                                                                          |
|------------------------------------|------------------------------------------------------------------------------------------------------|
| `DOMENESHOP_INTEGRATION`           | Set to `1`                                                                                           |
| `DOMENESHOP_INTEGRATION_DOMAIN`    | Set to the domain to use for testing.                                                                |                                                       |
| `DOMENESHOP_INTEGRATION_SUBDOMAIN` | The subdomain (host) to use when testing the provider. (Default `integration._cert-manager-testing`) |
| `DOMENESHOP_TOKEN`                 | Set to the token (key ID) from Domeneshop.                                                           |
| `DOMENESHOP_SECRET`                | Set to the secret (key secret) from Domeneshop.                                                      |

Run the integration tests:

```shell
$ go test -v -run 'Integration$' ./internal/...
```

