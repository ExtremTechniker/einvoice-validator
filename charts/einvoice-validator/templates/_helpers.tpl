{{- define "einvoice-validator.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "einvoice-validator.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "einvoice-validator.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "einvoice-validator.labels" -}}
helm.sh/chart: {{ include "einvoice-validator.chart" . }}
{{ include "einvoice-validator.selectorLabels" . }}
app.kubernetes.io/version: {{ include "einvoice-validator.tag" . | trunc 63 | trimSuffix "-" | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "einvoice-validator.selectorLabels" -}}
app.kubernetes.io/name: {{ include "einvoice-validator.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "einvoice-validator.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "einvoice-validator.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{- define "einvoice-validator.tag" -}}
{{- .Values.image.tag | default .Chart.AppVersion }}
{{- end }}

{{- define "einvoice-validator.image" -}}
{{- if .Values.image.digest }}
{{- printf "%s@%s" .Values.image.repository .Values.image.digest }}
{{- else }}
{{- printf "%s:%s" .Values.image.repository (include "einvoice-validator.tag" .) }}
{{- end }}
{{- end }}

{{- /* RULES_DIR: the custom configurations in order of precedence. */ -}}
{{- define "einvoice-validator.rulesDirs" -}}
{{- $dirs := list }}
{{- range .Values.customRules }}
{{- if not (regexMatch "^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$" .name) }}
{{- fail (printf "customRules: name %q must be a DNS label (lower case, digits, '-', '.')" .name) }}
{{- end }}
{{- if not .volume }}
{{- fail (printf "customRules: %s has no volume" .name) }}
{{- end }}
{{- $dirs = append $dirs (printf "/rules/%s" .name) }}
{{- end }}
{{- join ":" $dirs }}
{{- end }}
