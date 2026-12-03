# Source in a trusted release job using the short-lived installation token.
: "${SIGNING_KEY:?Set SKYVIEW_RELEASE_GPG_KEY in the release-versioning environment}"
: "${SIGNING_EMAIL:?Set SKYVIEW_RELEASE_SIGNING_EMAIL in the release-versioning environment}"
: "${APP_TOKEN:?A release App installation token is required}"
export GNUPGHOME
GNUPGHOME=$(mktemp -d)
trap 'gpgconf --kill gpg-agent; rm -rf "$GNUPGHOME"' EXIT
printf '%s\n' "$SIGNING_KEY" | gpg --batch --import
export SKYVIEW_RELEASE_FINGERPRINT
SKYVIEW_RELEASE_FINGERPRINT=$(gpg --batch --with-colons --list-secret-keys "$SIGNING_EMAIL" |
  awk -F: '$1 == "sec" {primary=1; next} $1 == "fpr" && primary {print $10; primary=0}')
[[ "$SKYVIEW_RELEASE_FINGERPRINT" =~ ^[A-F0-9]{40}$ ]]
git config user.name 'SkyView Release'
git config user.email "$SIGNING_EMAIL"
auth=$(printf 'x-access-token:%s' "$APP_TOKEN" | base64 -w0)
echo "::add-mask::$auth"
export GIT_CONFIG_COUNT=1
export GIT_CONFIG_KEY_0=http.https://github.com/.extraheader
export GIT_CONFIG_VALUE_0="AUTHORIZATION: basic $auth"
