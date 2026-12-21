{{- define "doc-stack.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | quote }}
app.kubernetes.io/part-of: doc-service-stack
app.kubernetes.io/managed-by: {{ .Release.Service | quote }}
{{- end }}
