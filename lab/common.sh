# common.sh — sourced by the laptop-side lab scripts.
LAB="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$LAB/lab.env"
SSHO=(-i "$SSH_KEY" -o BatchMode=yes -o ConnectTimeout=8 -o StrictHostKeyChecking=accept-new -o ServerAliveInterval=15)
on() { local h=$1; shift; ssh "${SSHO[@]}" "$LAB_USER@$h" "$@"; }
HOSTS=("$D1_HOST" "$D2_HOST" "$D3_HOST" "$D4_HOST")
IFS_=("$D1_IF" "$D2_IF" "$D3_IF" "$D4_IF")
