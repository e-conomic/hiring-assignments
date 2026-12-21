# Kubernetes deployment (superseded by Helm)

> **Deprecated.** This Kustomize setup has been replaced by the Helm chart in [`../charts/doc-stack`](../charts/doc-stack). Use [`../charts/doc-stack/README.md`](../charts/doc-stack/README.md) for deployment instructions.
>
> Do not apply these manifests to a cluster where the `doc-stack` Helm release is installed. Both tools would manage the same Deployments, Services, ConfigMaps, and PVCs, causing conflicting updates and unreliable rollbacks. This directory is kept for reference only and can be deleted once the Helm migration is confirmed.

These manifests deploy the dummy service, document service, Prometheus, and Grafana into the `doc-system` namespace. Every component uses a `ClusterIP` Service for stable cluster-internal DNS.

## Service DNS

From inside the namespace, workloads can use:

| Service | DNS name | Port |
| --- | --- | ---: |
| Dummy document provider | `dummy-service` | 3000 |
| Document service | `doc-service` | 8080 |
| Prometheus | `prometheus` | 9090 |
| Grafana | `grafana` | 3000 |

Fully qualified names use `<service>.doc-system.svc.cluster.local`.

The document service calls `http://dummy-service:3000`. Prometheus scrapes `doc-service:8080/metrics`, and Grafana queries `http://prometheus:9090`.

## Images

The manifests use these local image names:

```text
dummy-service:latest
doc-service:latest
doc-prometheus:latest
doc-grafana:latest
```

Build them from the `sre` directory:

```sh
docker build -t dummy-service ./dummy-pdf-or-png
docker build -t doc-service ./doc-service
docker build -t doc-prometheus ./prometheus
docker build -t doc-grafana ./grafana
```

For Docker Desktop Kubernetes, local images may be available directly with `imagePullPolicy: IfNotPresent`, depending on the Docker Desktop configuration. For kind, create a local cluster and load them explicitly:

```sh
kind create cluster --name doc-service

kind load docker-image --name doc-service \
  dummy-service:latest doc-service:latest \
  doc-prometheus:latest doc-grafana:latest
```

For a remote cluster, push versioned images to a registry and update the Deployment image fields.

## Create the Grafana Secret

No real Grafana password is committed. After creating the namespace, create the Secret:

```sh
kubectl apply -f k8s/namespace.yaml

kubectl -n doc-system create secret generic grafana-admin \
  --from-literal=admin-user=admin \
  --from-literal=admin-password='replace-with-a-secure-password' \
  --dry-run=client -o yaml | kubectl apply -f -
```

`secret.example.yaml` shows the expected keys and is intentionally excluded from Kustomize.

## Deploy

From the `sre` directory:

```sh
kubectl apply -k ./k8s
```

Check the resources:

```sh
kubectl -n doc-system get deployments,pods,services,pvc
kubectl -n doc-system rollout status deployment/doc-service
kubectl -n doc-system rollout status deployment/prometheus
kubectl -n doc-system rollout status deployment/grafana
```

Inspect a failing pod with:

```sh
kubectl -n doc-system describe pod <pod-name>
kubectl -n doc-system logs <pod-name>
```

## Access with port forwarding

ClusterIP Services are internal by default. Use port forwarding for local access:

```sh
kubectl -n doc-system port-forward svc/doc-service 8080:8080
kubectl -n doc-system port-forward svc/prometheus 9090:9090
kubectl -n doc-system port-forward svc/grafana 3001:3000
```

Run those commands in separate terminals, then open:

- Document service: http://localhost:8080
- Prometheus: http://localhost:9090
- Grafana: http://localhost:3001

Generate document traffic:

```sh
for id in 1 2 3 4 5; do
  curl -o /dev/null "http://localhost:8080/$id"
done
```

Prometheus scrapes every 15 seconds. Grafana loads the **Doc Service Overview** dashboard automatically.

## Verify internal DNS and connectivity

Run a temporary pod in the namespace:

```sh
kubectl -n doc-system run dns-check --rm -it \
  --image=busybox:1.37 --restart=Never -- \
  nslookup doc-service
```

You can also check Service endpoints:

```sh
kubectl -n doc-system get endpointslices
```

A Service with no ready endpoints usually indicates a label-selector mismatch, an unavailable pod, or a failing readiness probe.

## Update configuration

After changing a ConfigMap, apply it and restart the consuming Deployment:

```sh
kubectl apply -k ./k8s
kubectl -n doc-system rollout restart deployment/prometheus
kubectl -n doc-system rollout restart deployment/grafana
```

After rebuilding an application image with the same local tag, recreate the pods or perform a rollout restart. Versioned image tags are recommended for repeatable deployments.

## Remove the stack

```sh
kubectl delete -k ./k8s
```

This deletes the namespace and PersistentVolumeClaims defined by the manifests. Depending on the storage class's reclaim policy, underlying persistent volumes may also be deleted. Remove the Grafana Secret separately if needed:

```sh
kubectl -n doc-system delete secret grafana-admin --ignore-not-found
```

If the namespace has already been deleted, the Secret is deleted with it.

## Later improvements

- Add Ingress for controlled external HTTP/HTTPS access.
- Increase `doc-service` replicas and add a PodDisruptionBudget.
- Add NetworkPolicies to restrict internal traffic.
- Use the Prometheus Operator and a ServiceMonitor for Kubernetes-native scrape configuration.
- Use maintained observability Helm charts for production upgrades and HA options.
- Configure storage classes, backup, retention, and resource capacity for production.
