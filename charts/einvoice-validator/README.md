# Helm-Chart einvoice-validator

Betreibt den [einvoice-validator](https://github.com/ExtremTechniker/einvoice-validator) als
HTTP-Dienst (Weboberfläche, `POST /api/v1/validate`, KoSIT-kompatibles `POST /validator`) in
Kubernetes. Die Regeln (ZUGFeRD 2.5.2 / Factur-X 1.09.2, XRechnung 3.0.2 / EN 16931) sind im
Image eingebaut: keine Volumes, kein Java.

```sh
helm install einvoice-validator oci://ghcr.io/extremtechniker/charts/einvoice-validator --version X.Y.Z
helm test einvoice-validator
```

Das Chart liegt als OCI-Artefakt in der GitHub Container Registry; Chart- und Image-Version
sind gleich (Release-Tag `vX.Y.Z`). Aus dem Repository: `helm install einvoice-validator ./charts/einvoice-validator`.

## Werte

| Wert | Standard | |
|---|---|---|
| `replicaCount` | `2` | ohne `autoscaling.enabled` |
| `image.repository` / `tag` / `digest` | ghcr.io/extremtechniker/einvoice-validator / appVersion / – | `digest` hat Vorrang |
| `config.maxBodyMB` | `20` | max. Uploadgröße (MiB); beim Ingress-Controller entsprechend erhöhen |
| `config.logFormat` | `json` | oder `text` |
| `config.reportXSL` | – | andere KoSIT-Report-XSL (Pfad im Container, z. B. aus `extraVolumes`) |
| `customRules` | `[]` | eigene KoSIT-Konfigurationen statt der eingebauten, je `name` + `volume`, Reihenfolge = Vorrang |
| `ingress.*` | aus | klassisches Ingress |
| `httpRoute.*` | aus | Gateway API (`parentRefs` erforderlich) |
| `resources` | 100m / 384Mi, Limit 1Gi | ca. 280 MiB nach dem Laden der Regeln, mehr je laufender Prüfung |
| `autoscaling.*` | aus | HPA auf CPU (optional Speicher) |
| `podDisruptionBudget` | an, `maxUnavailable: 1` | oder `minAvailable` |
| `extraEnv`, `extraVolumes`, `extraVolumeMounts` | – | |
| `nodeSelector`, `tolerations`, `affinity`, `topologySpreadConstraints`, `priorityClassName` | – | |

Sicherheit: läuft als UID 65532 ohne Capabilities, mit schreibgeschütztem Root-Dateisystem und
ohne ServiceAccount-Token; der Dienst braucht keinen Zugriff auf die Kubernetes-API.

### Eigene Regeln

```yaml
customRules:
  - name: xrechnung-3.0.3            # → /rules/xrechnung-3.0.3, RULES_DIR in dieser Reihenfolge
    volume:
      image:                          # OCI-Image-Volume, Kubernetes ≥ 1.33
        reference: registry.example.com/rules/xrechnung:3.0.3
```

Jedes Volume muss eine KoSIT-Konfiguration mit `scenarios.xml` (siehe `rulesScenarios`) im
Wurzelverzeichnis enthalten. Mit `customRules` ersetzen diese die eingebauten Regeln vollständig.

Beispiele für die Werte: [`ci/`](ci/).
