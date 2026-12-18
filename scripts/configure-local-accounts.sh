#!/usr/bin/env bash
# Run inside the local identity-provider container only. Preserve existing users and client IDs.
set -euo pipefail
umask 077
work=$(mktemp -d)
trap 'rm -f "$work/kcadm.config"; rmdir "$work"' EXIT
admin=/opt/keycloak/bin/kcadm.sh
"$admin" config credentials --config "$work/kcadm.config" --server http://127.0.0.1:8080 \
  --realm master --user "$KC_BOOTSTRAP_ADMIN_USERNAME" --password "$KC_BOOTSTRAP_ADMIN_PASSWORD"
"$admin" update realms/hyperlooms-dev --config "$work/kcadm.config" -n \
  -s displayName=Hyperlooms -s loginTheme=hyperlooms -s registrationAllowed=true \
  -s loginWithEmailAllowed=true -s resetPasswordAllowed=true -s duplicateEmailsAllowed=false \
  -s 'passwordPolicy=length(12)' -s verifyEmail=true -s emailTheme=hyperlooms
# Never overwrite an existing delivery service when upgrading an older local realm.
smtp=$("$admin" get realms/hyperlooms-dev --config "$work/kcadm.config" --fields smtpServer)
if [[ "$smtp" != *'"host"'* ]]; then
  "$admin" update realms/hyperlooms-dev --config "$work/kcadm.config" -n \
    -s 'smtpServer={"host":"mailpit","port":"1025","from":"accounts@hyperlooms.test","fromDisplayName":"Hyperlooms"}'
fi
client=$("$admin" get clients --config "$work/kcadm.config" -r hyperlooms-dev \
  -q clientId=hyperlooms-local-client --fields id --format csv --noquotes)
[[ "$client" =~ ^[a-fA-F0-9-]{36}$ ]] || { echo "Local client not found" >&2; exit 1; }
"$admin" update "clients/$client" --config "$work/kcadm.config" -r hyperlooms-dev \
  -s 'attributes."post.logout.redirect.uris"=http://localhost:3000/console'
