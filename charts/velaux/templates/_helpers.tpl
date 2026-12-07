{{/* The names below match the velaux and velaux-portal addons, so either installs over the other. */}}

{{- define "velaux.portal" -}}
{{- if eq .Values.mode "portal" }}true{{ end -}}
{{- end -}}

{{- define "velaux.name" -}}
{{- if include "velaux.portal" . }}velaux-portal-server{{ else }}velaux-server{{ end -}}
{{- end -}}

{{- define "velaux.sa" -}}
{{- if .Values.serviceAccountName }}{{ .Values.serviceAccountName }}{{ else if include "velaux.portal" . }}kubevela-ux-portal{{ else }}kubevela-ux{{ end -}}
{{- end -}}

{{- define "velaux.storeNamespace" -}}
{{- if .Values.database }}{{ .Values.database }}{{ else if include "velaux.portal" . }}velaux-portal{{ else }}kubevela{{ end -}}
{{- end -}}

{{- define "velaux.dexConfigSecret" -}}
{{- if .Values.dexConfigSecret }}{{ .Values.dexConfigSecret }}{{ else if include "velaux.portal" . }}velaux-portal-dex-config{{ else }}dex-config{{ end -}}
{{- end -}}

{{- define "velaux.tlsSecret" -}}
{{ include "velaux.name" . }}-tls
{{- end -}}

{{- define "velaux.rbacConfigMap" -}}
{{- if include "velaux.portal" . }}velaux-portal-rbac-cm{{ else }}velaux-rbac-cm{{ end -}}
{{- end -}}

{{- define "velaux.platformRolesConfigMap" -}}
{{- if include "velaux.portal" . }}velaux-portal-platform-roles{{ else }}velaux-platform-roles{{ end -}}
{{- end -}}

{{- define "velaux.brandingConfigMap" -}}
{{- if include "velaux.portal" . }}velaux-portal-configuration{{ else }}velaux-configuration{{ end -}}
{{- end -}}

{{- define "velaux.tokenIntegrationsConfigMap" -}}
{{- if include "velaux.portal" . }}velaux-portal-token-integrations{{ else }}velaux-token-integrations{{ end -}}
{{- end -}}

{{/* The Secret a portal keeps a join token in for the hub on its cluster. */}}
{{- define "velaux.localHubTokenSecret" -}}velaux-local-hub-join{{- end -}}

{{/* A hub and a portal on one cluster reach each other over https. */}}
{{- define "velaux.serveTLS" -}}
{{- if or .Values.serviceTLS (and (include "velaux.portal" .) .Values.localHub) (and (not (include "velaux.portal" .)) .Values.joinLocalPortal) }}true{{ end -}}
{{- end -}}

{{- define "velaux.nodePort" -}}
{{- if .Values.nodePort }}{{ .Values.nodePort }}{{ else if include "velaux.portal" . }}30001{{ else }}30000{{ end -}}
{{- end -}}

{{- define "velaux.image" -}}
{{- $image := printf "%s:%s" .Values.image.repository (default .Chart.AppVersion .Values.image.tag) -}}
{{- if .Values.repo }}{{ printf "%s/%s" .Values.repo $image }}{{ else }}{{ $image }}{{ end -}}
{{- end -}}

{{- define "velaux.labels" -}}
app.kubernetes.io/name: velaux
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{- define "velaux.selector" -}}
app.oam.dev/component: {{ include "velaux.name" . }}
{{- end -}}

{{- define "velaux.saSubject" -}}
- kind: ServiceAccount
  name: {{ include "velaux.sa" . }}
  namespace: vela-system
{{- end -}}

{{/* A number as the addon writes it: whole numbers without an exponent. */}}
{{- define "velaux.number" -}}
{{- if eq (float64 .) (float64 (int64 .)) }}{{ int64 . }}{{ else }}{{ . }}{{ end -}}
{{- end -}}

{{/* The server's command, flag for flag what the addon passes. */}}
{{- define "velaux.command" -}}
{{- $v := .Values -}}
{{- $portal := include "velaux.portal" . -}}
{{- $name := include "velaux.name" . -}}
{{- $c := list "server" (printf "--datastore-type=%s" $v.dbType) "--feature-gates=EnableCacheJSFile=true" -}}
{{- if include "velaux.serveTLS" . -}}
{{- $c = concat $c (list (printf "--tls-secret=%s" (include "velaux.tlsSecret" .)) (printf "--tls-hosts=%s.vela-system.svc,%s.vela-system.svc.cluster.local" $name $name)) -}}
{{- end -}}
{{- if and $portal $v.localHub -}}
{{- $c = concat $c (list (printf "--local-hub=%s" $v.localHubName) (printf "--local-hub-token-secret=%s" (include "velaux.localHubTokenSecret" .))) -}}
{{- end -}}
{{- if $portal -}}
{{- $c = append $c (printf "--datastore-database=%s" (include "velaux.storeNamespace" .)) -}}
{{- else if $v.database -}}
{{- $c = append $c (printf "--datastore-database=%s" $v.database) -}}
{{- end -}}
{{- with $v.dbURL }}{{ $c = append $c (printf "--datastore-url=%s" .) }}{{ end -}}
{{- if not $portal -}}
{{- $c = append $c (printf "--feature-gates=EnableImpersonation=%t" $v.enableImpersonation) -}}
{{- end -}}
{{- if $v.enableRollouts }}{{ $c = append $c "--feature-gates=EnableRollouts=true" }}{{ end -}}
{{- if $portal }}{{ $c = append $c "--mode=portal" }}{{ end -}}
{{- with $v.trustedProxies }}{{ $c = append $c (printf "--trusted-proxies=%s" (join "," .)) }}{{ end -}}
{{- $c = append $c (printf "--service-key-lifetime=%s" $v.serviceKeyLifetime) -}}
{{- if and $portal (not (kindIs "invalid" $v.hubKeyRenewAt)) -}}
{{- $c = append $c (printf "--hub-key-renew-at=%d" (int64 $v.hubKeyRenewAt)) -}}
{{- end -}}
{{- if and $portal (not (kindIs "invalid" $v.allHubsCacheSize)) -}}
{{- $c = append $c (printf "--all-hubs-cache-size=%d" (int64 $v.allHubsCacheSize)) -}}
{{- end -}}
{{- with $v.rateLimits -}}
{{- if hasKey . "calls" }}{{ $c = append $c (printf "--rate-limit-calls=%s" (include "velaux.number" (get . "calls"))) }}{{ end -}}
{{- if hasKey . "callBurst" }}{{ $c = append $c (printf "--rate-limit-call-burst=%d" (int64 .callBurst)) }}{{ end -}}
{{- if hasKey . "signIns" }}{{ $c = append $c (printf "--rate-limit-sign-ins=%s" (include "velaux.number" (get . "signIns"))) }}{{ end -}}
{{- if hasKey . "signInBurst" }}{{ $c = append $c (printf "--rate-limit-sign-in-burst=%d" (int64 .signInBurst)) }}{{ end -}}
{{- if hasKey . "sourceSignIns" }}{{ $c = append $c (printf "--rate-limit-source-sign-ins=%s" (include "velaux.number" (get . "sourceSignIns"))) }}{{ end -}}
{{- if hasKey . "sourceSignInBurst" }}{{ $c = append $c (printf "--rate-limit-source-sign-in-burst=%d" (int64 .sourceSignInBurst)) }}{{ end -}}
{{- end -}}
{{- if and (not $portal) $v.joinLocalPortal -}}
{{- $c = concat $c (list "--portal-url=https://velaux-portal-server.vela-system.svc:8443" (printf "--hub-name=%s" $v.localHubName) "--hub-url=https://velaux-server.vela-system.svc:8443" (printf "--portal-join-token-secret=%s" (include "velaux.localHubTokenSecret" .)) "--portal-ca-secret=velaux-portal-server-tls") -}}
{{- end -}}
{{- if and (not $portal) $v.portal -}}
{{- $c = concat $c (list (printf "--portal-url=%s" $v.portal.url) (printf "--hub-name=%s" $v.portal.hubName) (printf "--hub-url=%s" $v.portal.hubURL)) -}}
{{- with $v.portal.hubAlias }}{{ $c = append $c (printf "--hub-alias=%s" .) }}{{ end -}}
{{- with $v.portal.hubLabels -}}
{{- $labels := list -}}
{{- range $k, $l := . }}{{ $labels = append $labels (printf "%s=%s" $k $l) }}{{ end -}}
{{- $c = append $c (printf "--hub-labels=%s" (join "," $labels)) -}}
{{- end -}}
{{- with $v.portal.keyAllowedFrom }}{{ $c = append $c (printf "--hub-key-allowed-from=%s" (join "," .)) }}{{ end -}}
{{- with $v.portal.hubCABundle }}{{ $c = append $c (printf "--hub-ca-bundle=%s" .) }}{{ end -}}
{{- end -}}
{{- if not (kindIs "invalid" $v.sso) }}{{ $c = append $c (printf "--sso=%t" $v.sso) }}{{ end -}}
{{- if not (kindIs "invalid" $v.disablePasswordLogin) }}{{ $c = append $c (printf "--disable-password-login=%t" $v.disablePasswordLogin) }}{{ end -}}
{{- with $v.publicURL }}{{ $c = append $c (printf "--public-url=%s" .) }}{{ end -}}
{{- with $v.dexServer }}{{ $c = append $c (printf "--dex-server=%s" .) }}{{ end -}}
{{- if or $portal $v.dexConfigSecret }}{{ $c = append $c (printf "--dex-config-secret=%s" (include "velaux.dexConfigSecret" .)) }}{{ end -}}
{{- if not $portal -}}
{{- with $v.portalAllowedConnectors }}{{ $c = append $c (printf "--portal-allowed-connectors=%s" (join "," .)) }}{{ end -}}
{{- with $v.portalRequiredGroups }}{{ $c = append $c (printf "--portal-required-groups=%s" (join "," .)) }}{{ end -}}
{{- end -}}
{{- with $v.initAdminSecret }}{{ $c = append $c (printf "--init-admin-secret=vela-system/%s" .) }}{{ end -}}
{{- $c = append $c (printf "--token-integrations-configmap=%s" (include "velaux.tokenIntegrationsConfigMap" .)) -}}
{{- $c = concat $c (list (printf "--rbac-configmap=%s" (include "velaux.rbacConfigMap" .)) (printf "--platform-roles-configmap=%s" (include "velaux.platformRolesConfigMap" .)) (printf "--customisation-configmap=%s" (include "velaux.brandingConfigMap" .))) -}}
{{- toYaml $c -}}
{{- end -}}
