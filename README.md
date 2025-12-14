# Tiramisu Operator

A Kubernetes operator for managing API access restrictions for AI agents within the Agent Runtime Control (ARC) platform.

## Description

The Tiramisu Operator is part of the Agent Runtime Control (ARC) platform, designed to provide fine-grained control over external API access for AI agents. It reads TiramisuConfig Custom Resource Definitions (CRDs) and dynamically provisions ConfigMaps and Redis entries that configure the Tiramisu proxy to restrict which external APIs agents can reach.

The operator enforces security by:
- Validating requested domains against an allowlist of permitted domains
- Creating namespace-specific ConfigMaps in the `tiramisu` namespace
- Updating Redis cache for real-time proxy configuration
- Providing status feedback on provisioned vs. rejected domains

## Architecture

The operator watches for `TiramisuConfig` custom resources and performs the following operations:

1. **Domain Validation**: Checks requested domains against the allowlist in `internal/controller/allowedDomains.txt`
2. **ConfigMap Management**: Creates/updates a ConfigMap in the `tiramisu` namespace with approved domains
3. **Redis Updates**: Updates Redis cache with the namespace-to-domains mapping for the Tiramisu proxy
4. **Status Reporting**: Updates the CR status to show which domains were provisioned or rejected

### Custom Resource Definition

```yaml
apiVersion: arc.tiramisu.citi.com/v1alpha1
kind: TiramisuConfig
metadata:
  name: feedback-processor-tc
  namespace: feedback-analyzer
spec:
  allowedDomains:
  - google.com
  - api.anthropic.com
```

## Getting Started

### Prerequisites
- go version v1.24.0+
- docker version 17.03+
- kubectl version v1.11.3+
- Access to a Kubernetes v1.11.3+ cluster
- Redis instance for caching proxy configuration

### To Deploy on the cluster
**Build and push your image to the location specified by `IMG`:**

```sh
make docker-build docker-push IMG=<some-registry>/tiramisu-operator:tag
```

**NOTE:** This image ought to be published in the personal registry you specified.
And it is required to have access to pull the image from the working environment.
Make sure you have the proper permission to the registry if the above commands don’t work.

**Install the CRDs into the cluster:**

```sh
make install
```

**Deploy the Manager to the cluster with the image specified by `IMG`:**

```sh
make deploy IMG=<some-registry>/tiramisu-operator:tag
```

> **NOTE**: If you encounter RBAC errors, you may need to grant yourself cluster-admin
privileges or be logged in as admin.

**Create instances of your solution**
Create a TiramisuConfig custom resource in your agent's namespace:

```sh
kubectl apply -k config/samples/
```

Example TiramisuConfig:
```yaml
apiVersion: arc.tiramisu.citi.com/v1alpha1
kind: TiramisuConfig
metadata:
  name: my-agent-config
  namespace: my-agent-namespace
spec:
  allowedDomains:
  - google.com
  - platform.openai.com
  - api.stripe.com
```

**Check the status of your configuration:**
```sh
kubectl get tiramisuconfig -n <namespace>
kubectl describe tiramisuconfig <name> -n <namespace>
```

The status will show which domains were successfully provisioned and which were rejected.

### To Uninstall
**Delete the instances (CRs) from the cluster:**

```sh
kubectl delete -k config/samples/
```

**Delete the APIs(CRDs) from the cluster:**

```sh
make uninstall
```

**UnDeploy the controller from the cluster:**

```sh
make undeploy
```

## How It Works

### Reconciliation Loop

When a TiramisuConfig resource is created or updated, the controller:

1. Validates each requested domain against the allowlist (`internal/controller/allowedDomains.txt`)
2. Creates a ConfigMap named `<namespace>-cm` in the `tiramisu` namespace containing approved domains
3. Updates Redis with key `<namespace>` and value as comma-separated list of domains
4. Updates the TiramisuConfig status with provisioning results

### Allowed Domains

The operator maintains a global allowlist of permitted domains in `internal/controller/allowedDomains.txt`. Currently permitted domains include:
- google.com
- platform.openai.com
- platform.claude.com
- api.stripe.com

To add new domains, update the allowlist file and redeploy the operator.

### Finalizers

The operator uses finalizers to ensure proper cleanup:
- When a TiramisuConfig is deleted, the operator removes the associated ConfigMap and Redis entry
- This prevents orphaned configurations in the Tiramisu proxy

## Project Distribution

Following the options to release and provide this solution to the users.

### By providing a bundle with all YAML files

1. Build the installer for the image built and published in the registry:

```sh
make build-installer IMG=<some-registry>/tiramisu-operator:tag
```

**NOTE:** The makefile target mentioned above generates an 'install.yaml'
file in the dist directory. This file contains all the resources built
with Kustomize, which are necessary to install this project without its
dependencies.

2. Using the installer

Users can just run 'kubectl apply -f <URL for YAML BUNDLE>' to install
the project, i.e.:

```sh
kubectl apply -f https://raw.githubusercontent.com/<org>/tiramisu-operator/<tag or branch>/dist/install.yaml
```

### By providing a Helm Chart

1. Build the chart using the optional helm plugin

```sh
operator-sdk edit --plugins=helm/v1-alpha
```

2. See that a chart was generated under 'dist/chart', and users
can obtain this solution from there.

**NOTE:** If you change the project, you need to update the Helm Chart
using the same command above to sync the latest changes. Furthermore,
if you create webhooks, you need to use the above command with
the '--force' flag and manually ensure that any custom configuration
previously added to 'dist/chart/values.yaml' or 'dist/chart/manager/manager.yaml'
is manually re-applied afterwards.

## Development

### Running Locally

For development and testing, you can run the operator locally:

```sh
make install
make run
```

### Building and Testing

```sh
# Run tests
make test

# Build the binary
make build

# Generate manifests and code
make manifests generate
```

### Modifying the Allowed Domains

To add or remove permitted domains:

1. Edit `internal/controller/allowedDomains.txt`
2. Add one domain per line
3. Rebuild and redeploy the operator

## Contributing

This project uses the Operator SDK and Kubebuilder framework. Contributions should follow these guidelines:

- Run `make test` before submitting changes
- Update CRD definitions in `api/v1alpha1/` if changing the API
- Run `make manifests generate` after API changes
- Ensure all tests pass with `make test`

**NOTE:** Run `make help` for more information on all potential `make` targets

More information can be found via the [Kubebuilder Documentation](https://book.kubebuilder.io/introduction.html)

## License

Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.

